from __future__ import annotations

import json
import threading
import time
from collections import OrderedDict
from collections.abc import Callable
from typing import Any

from redis.asyncio import Redis


class TTLCache[T]:
    """Small process-local TTL/LRU cache used when Redis is not configured."""

    def __init__(
        self,
        ttl_seconds: int,
        max_entries: int = 256,
        clock: Callable[[], float] = time.monotonic,
    ) -> None:
        self._ttl = ttl_seconds
        self._max_entries = max_entries
        self._clock = clock
        self._items: OrderedDict[str, tuple[float, T]] = OrderedDict()
        self._lock = threading.Lock()

    def get(self, key: str) -> T | None:
        if self._ttl <= 0:
            return None
        with self._lock:
            item = self._items.get(key)
            if item is None:
                return None
            expires_at, value = item
            if expires_at <= self._clock():
                self._items.pop(key, None)
                return None
            self._items.move_to_end(key)
            return value

    def set(self, key: str, value: T) -> None:
        if self._ttl <= 0:
            return
        with self._lock:
            self._items[key] = (self._clock() + self._ttl, value)
            self._items.move_to_end(key)
            while len(self._items) > self._max_entries:
                self._items.popitem(last=False)

    def clear(self) -> None:
        with self._lock:
            self._items.clear()


class RedisJSONCache:
    """Shared JSON cache for retrieval and embedding values.

    The caller owns full key names and TTLs; this class only performs JSON
    encoding and Redis access. Cache failures are handled by callers as misses.
    """

    def __init__(self, url: str, client: Redis | None = None) -> None:
        self._client = client or Redis.from_url(url, decode_responses=True)

    async def get_json(self, key: str) -> Any | None:
        raw = await self._client.get(key)
        if raw is None:
            return None
        try:
            return json.loads(raw)
        except (TypeError, ValueError):
            return None

    async def set_json(self, key: str, value: Any, ttl_seconds: int) -> None:
        if ttl_seconds <= 0:
            return
        await self._client.set(
            key,
            json.dumps(value, ensure_ascii=False, separators=(",", ":")),
            ex=ttl_seconds,
        )

    async def get_many_json(self, keys: list[str]) -> list[Any | None]:
        if not keys:
            return []
        values = await self._client.mget(keys)
        result: list[Any | None] = []
        for raw in values:
            if raw is None:
                result.append(None)
                continue
            try:
                result.append(json.loads(raw))
            except (TypeError, ValueError):
                result.append(None)
        return result

    async def set_many_json(
        self,
        values: dict[str, Any],
        ttl_seconds: int,
    ) -> None:
        if ttl_seconds <= 0 or not values:
            return
        pipeline = self._client.pipeline(transaction=False)
        for key, value in values.items():
            pipeline.set(
                key,
                json.dumps(value, ensure_ascii=False, separators=(",", ":")),
                ex=ttl_seconds,
            )
        await pipeline.execute()

    async def ping(self) -> None:
        await self._client.ping()

    async def delete(self, *keys: str) -> None:
        if keys:
            await self._client.delete(*keys)

    async def aclose(self) -> None:
        await self._client.aclose()