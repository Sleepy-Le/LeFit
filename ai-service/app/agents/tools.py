from __future__ import annotations

import asyncio
import logging
import time
from functools import wraps
from typing import Any

from app.errors import AI_UPSTREAM_TIMEOUT, AppError
from app.retrieval.search import KnowledgeRetriever, cache_hit


class ToolLimitError(Exception):
    pass


logger = logging.getLogger(__name__)


def bounded(*, detail=True):
    def decorate(fn):
        @wraps(fn)
        async def execute(self, *args, **kwargs):
            # Request-local only. Arguments never leave this executor or enter logs.
            key = (fn.__name__, repr(args), repr(sorted(kwargs.items())))
            start = time.monotonic()
            failure = "-"
            hit = key in self._memo
            try:
                if hit:
                    return self._memo[key]
                if detail:
                    self._detail_step()
                else:
                    self._step()
                async with asyncio.timeout(self.TIMEOUT):
                    value = await fn(self, *args, **kwargs)
                self._memo[key] = value
                hit = fn.__name__ == "search_knowledge" and cache_hit.get()
                return value
            except ToolLimitError:
                failure = "budget"
                raise
            except TimeoutError as exc:
                failure = "timeout"
                raise AI_UPSTREAM_TIMEOUT from exc
            except asyncio.CancelledError:
                failure = "cancelled"
                raise
            except AppError as exc:
                failure = exc.error_key
                raise
            except Exception:
                failure = "invalid_or_unavailable"
                raise
            finally:
                logger.info(
                    "tool=%s duration_ms=%d cache_hit=%s failure=%s",
                    fn.__name__,
                    (time.monotonic() - start) * 1000,
                    hit,
                    failure,
                )

        return execute

    return decorate


class ToolExecutor:
    TIMEOUT = 5.0
    MAX_DETAIL_CALLS = 2
    MAX_STEPS = 4

    def __init__(
        self,
        retriever: KnowledgeRetriever,
        go_client: Any,
        top_k: int = 5,
    ) -> None:
        self._retriever = retriever
        self._go_client = go_client
        self._top_k = top_k
        self.detail_calls = 0
        self.steps = 0
        self._memo = {}

    @bounded()
    async def facts(self, uid, rid, params):
        return await self._go_client.get_chat_facts(uid, rid, params)

    @bounded(detail=False)
    async def preferences(self, tool, uid, rid, query):
        return await tool.search(uid, rid, query)

    @bounded(detail=False)
    async def personal(self, tool, uid, rid, question):
        from app.agents.recall import personal_answer

        return await personal_answer(tool, uid, rid, question)

    @bounded(detail=False)
    async def search_knowledge(self, query: str, request_id: str):
        return await self._retriever.search(
            query,
            request_id=request_id,
            top_k=self._top_k,
        )

    @bounded()
    async def search_published_equipment(
        self,
        query: str,
        request_id: str,
        limit: int = 3,
        *,
        muscle: str | None = None,
        category_id: int | None = None,
        page: int = 1,
    ) -> list[dict[str, Any]]:
        filters = {}
        if muscle or category_id is not None or page != 1:
            filters = {"muscle": muscle, "category_id": category_id, "page": page}
        items = await self._go_client.search_published_equipment(
            query[:100], limit, request_id, **filters
        )
        return [
            item
            for item in items
            if isinstance(item, dict) and item.get("status", "published") == "published"
        ]

    @bounded()
    async def search_published_exercises(self, query: str, request_id: str) -> list[dict[str, Any]]:
        items = await self._go_client.search_published_exercises(query[:100], request_id)
        return [x for x in items if isinstance(x, dict) and x.get("status") == "published"]

    @bounded()
    async def get_published_equipment(
        self,
        equipment_id: int,
        request_id: str,
    ) -> dict[str, Any] | None:
        item = await self._go_client.get_published_equipment(equipment_id, request_id)
        if (
            not item
            or item.get("status", "published") != "published"
            or item.get("id") != equipment_id
        ):
            return None
        return item

    @bounded()
    async def get_recent_sessions(self, user_id: int, request_id: str) -> dict[str, Any]:
        return await self._go_client.get_training_summary(user_id, request_id)

    @bounded()
    async def get_checkin_summary(
        self,
        user_id: int,
        request_id: str,
        days: int = 7,
    ) -> dict[str, Any]:
        return await self._go_client.get_checkin_summary(user_id, days, request_id)

    @bounded()
    async def get_user_profile(self, user_id: int, request_id: str) -> dict[str, Any] | None:
        return await self._go_client.get_ai_context(user_id, request_id)

    def _step(self) -> None:
        self.steps += 1
        if self.steps > self.MAX_STEPS:
            raise ToolLimitError("tool loop exceeded 4 steps")

    def _detail_step(self) -> None:
        self.detail_calls += 1
        if self.detail_calls > self.MAX_DETAIL_CALLS:
            raise ToolLimitError("detail tool calls exceeded 2")
        self._step()
