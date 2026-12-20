from __future__ import annotations

import os
import uuid

import pytest

from app.retrieval.cache import RedisJSONCache, TTLCache


class Clock:
    def __init__(self) -> None:
        self.value = 0.0

    def __call__(self) -> float:
        return self.value


def test_cache_hit_and_expiry() -> None:
    clock = Clock()
    cache: TTLCache[str] = TTLCache(ttl_seconds=10, clock=clock)
    cache.set("a", "value")

    assert cache.get("a") == "value"
    clock.value = 11
    assert cache.get("a") is None


def test_cache_evicts_oldest_entry() -> None:
    cache: TTLCache[str] = TTLCache(ttl_seconds=10, max_entries=2, clock=lambda: 0)
    cache.set("a", "1")
    cache.set("b", "2")
    cache.set("c", "3")

    assert cache.get("a") is None
    assert cache.get("b") == "2"
    assert cache.get("c") == "3"


def test_cache_can_be_disabled() -> None:
    cache: TTLCache[str] = TTLCache(ttl_seconds=0)
    cache.set("a", "value")

    assert cache.get("a") is None


class FakeRedis:
    def __init__(self) -> None:
        self.values: dict[str, str] = {}

    async def get(self, key: str) -> str | None:
        return self.values.get(key)

    async def set(self, key: str, value: str, ex: int | None = None) -> bool:
        del ex
        self.values[key] = value
        return True

    async def mget(self, keys: list[str]) -> list[str | None]:
        return [self.values.get(key) for key in keys]

    def pipeline(self, transaction: bool = False) -> FakePipeline:
        return FakePipeline(self)

    async def delete(self, *keys: str) -> None:
        for key in keys:
            self.values.pop(key, None)

    async def ping(self) -> bool:
        return True

    async def aclose(self) -> None:
        return None


class FakePipeline:
    def __init__(self, redis: FakeRedis) -> None:
        self._redis = redis
        self._values: dict[str, str] = {}

    def set(self, key: str, value: str, ex: int | None = None) -> FakePipeline:
        del ex
        self._values[key] = value
        return self

    async def execute(self) -> None:
        self._redis.values.update(self._values)


@pytest.mark.asyncio
async def test_redis_json_cache_round_trip() -> None:
    cache = RedisJSONCache("redis://unused", client=FakeRedis())
    await cache.set_json("a", {"items": [1, 2]}, ttl_seconds=10)
    assert await cache.get_json("a") == {"items": [1, 2]}

    await cache.set_many_json({"b": [1.0, 2.0], "c": {"x": True}}, ttl_seconds=10)
    assert await cache.get_many_json(["b", "missing", "c"]) == [
        [1.0, 2.0],
        None,
        {"x": True},
    ]

    await cache.delete("a")
    assert await cache.get_json("a") is None


@pytest.mark.asyncio
async def test_redis_json_cache_real_redis() -> None:
    url = os.getenv("LEFIT_AI_REDIS_CACHE_URL")
    if not url:
        pytest.skip("LEFIT_AI_REDIS_CACHE_URL is not set")
    cache = RedisJSONCache(url)
    key = f"lefit:test:cache:{uuid.uuid4()}"
    try:
        await cache.ping()
        await cache.set_json(key, {"value": 42}, ttl_seconds=30)
        assert await cache.get_json(key) == {"value": 42}
    finally:
        await cache.delete(key)
        await cache.aclose()