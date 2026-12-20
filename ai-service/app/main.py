from __future__ import annotations

import asyncio
import contextlib
import logging
import re
import uuid
from contextlib import asynccontextmanager
from typing import Any

from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from langgraph.checkpoint.memory import InMemorySaver
from langgraph.checkpoint.redis.aio import AsyncRedisSaver

from app.agents.pipeline import (
    build_professional_agents,
    build_professional_graph,
)
from app.agents.pose_report import PoseReportAgent
from app.agents.router import StructuredIntentClassifier, build_intent_graph
from app.api import (
    routes_chat,
    routes_health,
    routes_imaging,
    routes_journal,
    routes_knowledge,
    routes_memory,
    routes_pose,
    routes_support,
    routes_vision,
)
from app.api.envelope import envelope
from app.clients.embeddings import EmbeddingClient
from app.clients.go_internal import GoInternalClient
from app.clients.llm import LLMClient
from app.clients.postgres import PostgresKnowledgeStore
from app.clients.vision import VisionClient
from app.config import Settings, get_settings
from app.errors import SYSTEM_INTERNAL, AppError
from app.imaging import StickerRenderer
from app.retrieval.cache import RedisJSONCache
from app.retrieval.indexer import KnowledgeIndexer
from app.retrieval.memory import MemoryStore, MemoryTool
from app.retrieval.search import KnowledgeRetriever
from app.rules import load_default_rules


class OperationalFilter(logging.Filter):
    def filter(self, record: logging.LogRecord) -> bool:
        # Third-party exception text may contain signed requests or payloads.
        if record.name == "uvicorn.access":
            return False
        if not record.name.startswith("app.") or record.exc_info or record.stack_info:
            if record.levelno < logging.WARNING:
                return False
            record.msg, record.args = "dependency or application failure", ()
            record.exc_info = record.exc_text = record.stack_info = None
        return True


def configure_logging() -> None:
    logging.basicConfig(level=logging.INFO)
    access = logging.getLogger("uvicorn.access")
    access.disabled = True
    for name in ("", "uvicorn", "uvicorn.error"):
        for handler in logging.getLogger(name).handlers:
            if isinstance(handler, logging.StreamHandler) and not any(
                isinstance(f, OperationalFilter) for f in handler.filters
            ):
                handler.addFilter(OperationalFilter())


def create_app(
    settings: Settings | None = None,
    classifier: Any = None,
    go_client: Any = None,
    embedding_client: Any = None,
    knowledge_store: Any = None,
    knowledge_retriever: Any = None,
    professional_graph: Any = None,
    sticker_renderer: Any = None,
    vision_client: Any = None,
    pose_report_agent: Any = None,
) -> FastAPI:
    configure_logging()
    settings = settings or get_settings()


    # httpx INFO includes internal user paths, date filters and query parameters.
    logging.getLogger("httpx").setLevel(logging.WARNING)
    llm = LLMClient(settings)
    internal_client = go_client or GoInternalClient(settings)
    intent_classifier = classifier or StructuredIntentClassifier(llm.model)
    professional_pipeline = professional_graph or build_professional_graph(
        build_professional_agents(llm.model),
        rules=load_default_rules(),
    )
    redis_cache = RedisJSONCache(settings.redis_cache_url)
    embeddings = embedding_client or EmbeddingClient(settings, cache=redis_cache)
    private_embeddings = EmbeddingClient(settings, cache=None)
    knowledge = knowledge_store or PostgresKnowledgeStore(settings)
    knowledge_indexer = KnowledgeIndexer(embeddings, knowledge, internal_client)
    retriever = knowledge_retriever or KnowledgeRetriever(
        settings,
        embeddings,
        knowledge,
        internal_client,
        cache=redis_cache,
    )
    renderer = sticker_renderer or StickerRenderer(settings)
    vision = vision_client or VisionClient(settings)
    pose_report = pose_report_agent or PoseReportAgent(llm.model)

    @asynccontextmanager
    async def lifespan(app: FastAPI):
        logger = logging.getLogger(__name__)
        validate_model = getattr(renderer, "validate", None)
        if validate_model is not None:
            await asyncio.to_thread(validate_model)
            logger.info("sticker model loaded and validated at startup")
        logger.info(
            "ai startup checks: vision_configured=%s "
            "embedding_configured=%s checkpointer=%s",
            bool(settings.vision_api_key),
            bool(settings.embedding_api_key),
            settings.checkpointer_backend,
        )
        if not settings.vision_api_key:
            logger.warning("vision model key is missing; image recognition will fail explicitly")
        if not settings.embedding_api_key:
            logger.warning("embedding key is missing; knowledge retrieval will fail explicitly")
        idle_task = asyncio.create_task(_sticker_idle_loop(renderer))
        try:
            if settings.checkpointer_backend == "redis":
                async with AsyncRedisSaver.from_conn_string(settings.redis_url) as saver:
                    await saver.asetup()
                    app.state.checkpointer = saver
                    app.state.intent_graph = build_intent_graph(intent_classifier)
                    yield
            else:
                saver = InMemorySaver()
                app.state.checkpointer = saver
                app.state.intent_graph = build_intent_graph(intent_classifier)
                yield
        finally:
            app.state.draining = True
            idle_task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await idle_task
            await app.state.llm.aclose()
            if app.state.go_client is not None:
                await app.state.go_client.aclose()
            if app.state.vision_client is not None:
                await app.state.vision_client.aclose()
            await private_embeddings.aclose()
            await app.state.embedding_client.aclose()
            if app.state.knowledge_store is not None:
                app.state.knowledge_store.aclose()
            if app.state.redis_cache is not None:
                await app.state.redis_cache.aclose()

    app = FastAPI(title=settings.app_name, lifespan=lifespan)
    app.state.settings = settings
    app.state.draining = False
    app.state.llm = llm
    app.state.go_client = internal_client
    app.state.professional_graph = professional_pipeline
    app.state.embedding_client = embeddings
    app.state.memory_tool = MemoryTool(internal_client, MemoryStore(knowledge), private_embeddings)
    app.state.knowledge_store = knowledge
    app.state.redis_cache = redis_cache
    app.state.knowledge_indexer = knowledge_indexer
    app.state.knowledge_retriever = retriever
    app.state.sticker_renderer = renderer
    app.state.vision_client = vision
    app.state.pose_report_agent = pose_report

    @app.middleware("http")
    async def request_id_middleware(request: Request, call_next):
        rid = request.headers.get("X-Request-ID", "")
        if not re.fullmatch(r"[a-zA-Z0-9._-]{1,64}", rid):
            rid = uuid.uuid4().hex
        request.state.request_id = rid
        response = await call_next(request)
        response.headers["X-Request-ID"] = rid
        return response

    @app.exception_handler(AppError)
    async def app_error_handler(request: Request, exc: AppError) -> JSONResponse:
        return JSONResponse(
            status_code=exc.http_status,
            content=envelope(
                request,
                code=exc.code,
                error_key=exc.error_key,
                message=exc.message,
                data=exc.data,
            ),
        )

    @app.exception_handler(RequestValidationError)
    async def validation_error_handler(
        request: Request, exc: RequestValidationError
    ) -> JSONResponse:
        fields = []
        for error in exc.errors():
            location = [str(part) for part in error.get("loc", ()) if part != "body"]
            fields.append(
                {
                    "field": ".".join(location) or "body",
                    "message": error.get("msg", "参数格式不正确"),
                }
            )
        return JSONResponse(
            status_code=400,
            content=envelope(
                request,
                code=1001,
                error_key="AUTH_INVALID_INPUT",
                message="请求参数校验失败",
                data={"fields": fields},
            ),
        )

    @app.exception_handler(Exception)
    async def unhandled_error_handler(request: Request, exc: Exception) -> JSONResponse:
        logging.getLogger(__name__).error(
            "unhandled request error",
            extra={"request_id": getattr(request.state, "request_id", "")},
        )
        return JSONResponse(
            status_code=500,
            content=envelope(
                request,
                code=SYSTEM_INTERNAL.code,
                error_key=SYSTEM_INTERNAL.error_key,
                message=SYSTEM_INTERNAL.message,
            ),
        )

    app.include_router(routes_health.router)
    app.include_router(routes_chat.router)
    app.include_router(routes_support.router)
    app.include_router(routes_memory.router)
    app.include_router(routes_knowledge.router)
    app.include_router(routes_imaging.router)
    app.include_router(routes_vision.router)
    app.include_router(routes_pose.router)
    app.include_router(routes_journal.router)
    return app


async def _sticker_idle_loop(renderer: Any) -> None:
    release = getattr(renderer, "release_if_idle", None)
    if release is None:
        return
    while True:
        await asyncio.sleep(60)
        release()