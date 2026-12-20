from __future__ import annotations

import hashlib
import logging
from collections.abc import Iterable
from typing import Any

import httpx

from app.config import Settings
from app.errors import AI_CONFIG_MISSING, AI_EMBEDDING_FAILED
from app.privacy import provider_check, scope
from app.retrieval.cache import RedisJSONCache

logger = logging.getLogger(__name__)


class EmbeddingClient:
    """OpenAI-compatible /v1/embeddings client.

    Retries belong to the index task, not this client: a failed batch raises
    AI_EMBEDDING_FAILED and the task decides whether to retry the document.
    """

    def __init__(
        self,
        settings: Settings,
        transport: httpx.AsyncBaseTransport | None = None,
        cache: RedisJSONCache | None = None,
    ) -> None:
        if not settings.embedding_base_url or not settings.embedding_model:
            raise AI_CONFIG_MISSING
        if not settings.embedding_api_key:
            raise AI_CONFIG_MISSING
        self._url = settings.embedding_base_url.rstrip("/") + "/embeddings"
        self._model = settings.embedding_model
        self._dimension = settings.embedding_dimension
        self._batch_size = min(max(1, settings.embedding_batch_size), 20)
        self._cache = cache
        self._cache_ttl = settings.embedding_cache_ttl_seconds
        self._client = httpx.AsyncClient(
            headers={"Authorization": f"Bearer {settings.embedding_api_key}"},
            timeout=settings.embedding_timeout_seconds,
            transport=transport,
            event_hooks={"request": [provider_check]},
        )

    @property
    def dimension(self) -> int:
        return self._dimension

    async def embed(self, texts: list[str]) -> list[list[float]]:
        if not texts:
            return []
        if scope.get() is not None or self._cache is None or self._cache_ttl <= 0:
            return await self._embed_all(texts)

        keys = [self._cache_key(text) for text in texts]
        cached: list[Any | None] = []
        try:
            cached = await self._cache.get_many_json(keys)
        except Exception:
            logger.warning("embedding cache read failed")

        results: list[list[float] | None] = [None] * len(texts)
        missing_indices: list[int] = []
        for index in range(len(texts)):
            value = cached[index] if index < len(cached) else None
            vector = _vector(value, self._dimension)
            if vector is None:
                missing_indices.append(index)
            else:
                results[index] = vector
        if not missing_indices:
            return [vector for vector in results if vector is not None]

        missing_texts = [texts[index] for index in missing_indices]
        vectors = await self._embed_all(missing_texts)
        cache_values: dict[str, list[float]] = {}
        for offset, vector in enumerate(vectors):
            index = missing_indices[offset]
            results[index] = vector
            cache_values[keys[index]] = vector
        try:
            await self._cache.set_many_json(cache_values, self._cache_ttl)
        except Exception:
            logger.warning("embedding cache write failed")
        return [vector for vector in results if vector is not None]

    async def _embed_all(self, texts: list[str]) -> list[list[float]]:
        vectors: list[list[float]] = []
        for batch in _batches(texts, self._batch_size):
            vectors.extend(await self._embed_batch(batch))
        return vectors

    def _cache_key(self, text: str) -> str:
        digest = hashlib.sha256(text.encode("utf-8")).hexdigest()
        return f"lefit:cache:emb:{self._model}:{self._dimension}:{digest}"

    async def _embed_batch(self, texts: list[str]) -> list[list[float]]:
        try:
            response = await self._client.post(
                self._url,
                json={
                    "model": self._model,
                    "input": texts,
                    "dimensions": self._dimension,
                },
            )
        except httpx.TimeoutException as exc:
            raise AI_EMBEDDING_FAILED from exc
        except httpx.HTTPError as exc:
            raise AI_EMBEDDING_FAILED from exc

        if response.status_code != 200:
            raise AI_EMBEDDING_FAILED

        try:
            payload = response.json()
            items = payload.get("data")
        except ValueError as exc:
            raise AI_EMBEDDING_FAILED from exc
        if not isinstance(items, list) or len(items) != len(texts):
            raise AI_EMBEDDING_FAILED

        ordered = sorted(items, key=lambda item: item.get("index", 0))
        vectors: list[list[float]] = []
        for item in ordered:
            vector = item.get("embedding")
            if not isinstance(vector, list) or len(vector) != self._dimension:
                raise AI_EMBEDDING_FAILED
            vectors.append([float(value) for value in vector])
        return vectors

    async def aclose(self) -> None:
        await self._client.aclose()


def _batches(values: list[str], size: int) -> Iterable[list[str]]:
    for index in range(0, len(values), size):
        yield values[index : index + size]


def _vector(value: Any, dimension: int) -> list[float] | None:
    if not isinstance(value, list) or len(value) != dimension:
        return None
    try:
        return [float(item) for item in value]
    except (TypeError, ValueError):
        return None