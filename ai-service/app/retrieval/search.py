from __future__ import annotations

import asyncio
import hashlib
import inspect
import logging
from contextvars import ContextVar
from dataclasses import asdict, dataclass
from typing import Any

from app.clients.embeddings import EmbeddingClient
from app.clients.go_internal import GoInternalClient
from app.clients.postgres import PostgresKnowledgeStore
from app.config import Settings
from app.errors import AI_RETRIEVAL_FAILED, AppError
from app.privacy import scope
from app.retrieval.cache import RedisJSONCache, TTLCache

logger = logging.getLogger(__name__)


@dataclass(frozen=True)
class RetrievedChunk:
    chunk_id: str
    doc_id: str
    doc_version: int
    title: str
    section_path: str
    source_name: str
    text: str
    score: float
    dense_score: float | None
    text_score: float | None


@dataclass(frozen=True)
class SearchOutcome:
    items: list[RetrievedChunk]
    knowledge_version: int


# Per coroutine, never mutate a shared SearchOutcome just to report a hit.
cache_hit = ContextVar("knowledge_cache_hit", default=False)


def _validated_hit(cached: SearchOutcome, allowed: dict[str, tuple[int, str]]) -> SearchOutcome:
    cache_hit.set(True)
    items = [
        x
        for x in cached.items
        if x.chunk_id and x.text.strip() and allowed.get(x.doc_id, (None,))[0] == x.doc_version
    ]
    if len(items) == len(cached.items):
        return cached
    return SearchOutcome(items, cached.knowledge_version)


class KnowledgeRetriever:
    def __init__(
        self,
        settings: Settings,
        embedding: EmbeddingClient,
        store: PostgresKnowledgeStore,
        go_client: GoInternalClient,
        cache: TTLCache[SearchOutcome] | RedisJSONCache | None = None,
    ) -> None:
        self._settings = settings
        self._embedding = embedding
        self._store = store
        self._go_client = go_client
        self._cache = cache or TTLCache[SearchOutcome](
            settings.retrieval_cache_ttl_seconds,
        )
        self._locks: dict[str, asyncio.Lock] = {}

    async def search(
        self,
        query: str,
        request_id: str = "",
        top_k: int | None = None,
    ) -> SearchOutcome:
        cache_hit.set(False)
        query = query.strip()
        if not query:
            return SearchOutcome(items=[], knowledge_version=0)

        state = await self._go_client.get_knowledge_state(request_id)
        knowledge_version = int(state.get("version") or 0)
        allowed = _published_versions(state.get("documents") or [])
        if not allowed:
            return SearchOutcome(items=[], knowledge_version=knowledge_version)

        limit = top_k if top_k is not None else self._settings.retrieval_top_k
        limit = max(1, min(limit, 50))
        if scope.get() is not None:
            return await self._search_uncached(query, knowledge_version, allowed, limit)
        cache_key = _cache_key(query, knowledge_version, limit)
        cached = await self._cache_get(cache_key)
        if cached is not None:
            return _validated_hit(cached, allowed)

        lock = self._lock_for(cache_key)
        async with lock:
            cached = await self._cache_get(cache_key)
            if cached is not None:
                return _validated_hit(cached, allowed)
            outcome = await self._search_uncached(
                query,
                knowledge_version,
                allowed,
                limit,
            )
            await self._cache_set(cache_key, outcome)
            return outcome

    async def _search_uncached(
        self,
        query: str,
        knowledge_version: int,
        allowed: dict[str, tuple[int, str]],
        limit: int,
    ) -> SearchOutcome:
        try:
            vectors = await self._embedding.embed([query])
            dense_hits = await asyncio.to_thread(
                self._store.search_dense,
                vectors[0],
                self._settings.retrieval_dense_limit,
            )
            text_hits = await asyncio.to_thread(
                self._store.search_fulltext,
                query,
                self._settings.retrieval_fulltext_limit,
            )
        except AppError:
            raise
        except Exception as exc:
            raise AI_RETRIEVAL_FAILED from exc

        dense_top = _score(dense_hits[0], "dense_score") if dense_hits else 0.0
        text_top = _score(text_hits[0], "text_score") if text_hits else 0.0
        if dense_top < self._settings.retrieval_min_similarity and text_top <= 0:
            return SearchOutcome(items=[], knowledge_version=knowledge_version)

        fused = _reciprocal_rank_fusion(
            dense_hits,
            text_hits,
            self._settings.retrieval_rrf_k,
        )
        items: list[RetrievedChunk] = []
        for entry in fused:
            hit = entry["hit"]
            doc_id = str(_field(hit, "doc_id") or "")
            doc_version = int(_field(hit, "doc_version") or 0)
            published = allowed.get(doc_id)
            if (
                published is None
                or published[0] != doc_version
                or not str(_field(hit, "text") or "").strip()
            ):
                continue
            source_name = str(_field(hit, "source_name") or "")
            items.append(
                RetrievedChunk(
                    chunk_id=str(_field(hit, "chunk_id") or ""),
                    doc_id=doc_id,
                    doc_version=doc_version,
                    title=published[1] or source_name,
                    section_path=str(_field(hit, "section_path") or ""),
                    source_name=source_name,
                    text=str(_field(hit, "text") or ""),
                    score=float(entry["rrf"]),
                    dense_score=entry["dense"],
                    text_score=entry["text"],
                )
            )
            if len(items) >= limit:
                break
        return SearchOutcome(items=items, knowledge_version=knowledge_version)

    def _lock_for(self, key: str) -> asyncio.Lock:
        lock = self._locks.get(key)
        if lock is None:
            lock = asyncio.Lock()
            self._locks[key] = lock
        return lock

    async def _cache_get(self, key: str) -> SearchOutcome | None:
        cache = self._cache
        if cache is None:
            return None
        try:
            if hasattr(cache, "get_json"):
                value = await cache.get_json(key)
            else:
                value = cache.get(key)
                if inspect.isawaitable(value):
                    value = await value
        except Exception:
            logger.warning("retrieval cache read failed")
            return None
        return _outcome_from_cache(value)

    async def _cache_set(self, key: str, outcome: SearchOutcome) -> None:
        cache = self._cache
        if cache is None:
            return
        try:
            if hasattr(cache, "set_json"):
                await cache.set_json(
                    key,
                    _outcome_to_cache(outcome),
                    self._settings.retrieval_cache_ttl_seconds,
                )
                return
            value = cache.set(key, outcome)
            if inspect.isawaitable(value):
                await value
        except Exception:
            logger.warning("retrieval cache write failed")


def _published_versions(documents: list[dict[str, Any]]) -> dict[str, tuple[int, str]]:
    allowed: dict[str, tuple[int, str]] = {}
    for document in documents:
        try:
            doc_id = str(document["doc_id"])
            version = int(document["version"])
        except (KeyError, TypeError, ValueError):
            continue
        title = str(document.get("title") or "")
        allowed[doc_id] = (version, title)
    return allowed


def _cache_key(query: str, knowledge_version: int, limit: int) -> str:
    normalized = " ".join(query.lower().split())
    digest = hashlib.sha256(normalized.encode("utf-8")).hexdigest()
    return f"{knowledge_version}:{limit}:{digest}"


def _outcome_to_cache(outcome: SearchOutcome) -> dict[str, Any]:
    return {
        "knowledge_version": outcome.knowledge_version,
        "items": [asdict(item) for item in outcome.items],
    }


def _outcome_from_cache(value: Any) -> SearchOutcome | None:
    if isinstance(value, SearchOutcome):
        return value
    if not isinstance(value, dict):
        return None
    try:
        knowledge_version = int(value.get("knowledge_version") or 0)
        raw_items = value.get("items")
        if not isinstance(raw_items, list):
            return None
        items = [RetrievedChunk(**item) for item in raw_items if isinstance(item, dict)]
    except (TypeError, ValueError):
        return None
    return SearchOutcome(items=items, knowledge_version=knowledge_version)


def _reciprocal_rank_fusion(
    dense_hits: list[dict[str, Any]],
    text_hits: list[dict[str, Any]],
    k: int,
) -> list[dict[str, Any]]:
    merged: dict[str, dict[str, Any]] = {}
    for rank, hit in enumerate(dense_hits, start=1):
        key = str(_field(hit, "chunk_id") or "")
        if not key:
            continue
        entry = merged.setdefault(
            key,
            {"hit": hit, "rrf": 0.0, "dense": None, "text": None},
        )
        entry["rrf"] += 1.0 / (k + rank)
        entry["dense"] = _score(hit, "dense_score")
    for rank, hit in enumerate(text_hits, start=1):
        key = str(_field(hit, "chunk_id") or "")
        if not key:
            continue
        entry = merged.setdefault(
            key,
            {"hit": hit, "rrf": 0.0, "dense": None, "text": None},
        )
        entry["rrf"] += 1.0 / (k + rank)
        entry["text"] = _score(hit, "text_score")
    return sorted(merged.values(), key=_rank_key)


def _rank_key(entry: dict[str, Any]) -> tuple[float, str]:
    return (-entry["rrf"], str(_field(entry["hit"], "chunk_id") or ""))


def _score(hit: dict[str, Any], name: str) -> float:
    try:
        return float(hit.get(name, 0.0))
    except (TypeError, ValueError):
        return 0.0


def _field(hit: dict[str, Any], name: str) -> Any:
    if name in hit:
        return hit[name]
    entity = hit.get("entity")
    if isinstance(entity, dict):
        return entity.get(name)
    return None
