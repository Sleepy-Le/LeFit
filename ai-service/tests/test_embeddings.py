from __future__ import annotations

import json

import httpx
import pytest

from app.clients.embeddings import EmbeddingClient
from app.config import Settings
from app.errors import AppError


def make_settings(**overrides) -> Settings:
    values = {
        "internal_secret": "x" * 32,
        "model_api_key": "test-key",
        "embedding_base_url": "http://embed.test/v1",
        "embedding_model": "test-embedding",
        "embedding_api_key": "test-embedding-key",
        "embedding_dimension": 4,
        "embedding_batch_size": 2,
    }
    values.update(overrides)
    return Settings(_env_file=None, **values)


@pytest.mark.asyncio
async def test_embed_splits_batches_and_sorts_by_index() -> None:
    requests: list[dict] = []

    def handler(request: httpx.Request) -> httpx.Response:
        payload = json.loads(request.content)
        requests.append(payload)
        data = [
            {"object": "embedding", "index": index, "embedding": [float(index)] * 4}
            for index in reversed(range(len(payload["input"])))
        ]
        return httpx.Response(200, json={"object": "list", "data": data, "model": "test"})

    client = EmbeddingClient(make_settings(), transport=httpx.MockTransport(handler))
    try:
        vectors = await client.embed(["a", "b", "c"])
    finally:
        await client.aclose()

    assert len(requests) == 2
    assert requests[0]["input"] == ["a", "b"]
    assert requests[0]["dimensions"] == 4
    assert requests[1]["input"] == ["c"]
    assert requests[1]["dimensions"] == 4
    assert len(vectors) == 3
    assert vectors[0] == [0.0, 0.0, 0.0, 0.0]
    assert vectors[1] == [1.0, 1.0, 1.0, 1.0]
    assert vectors[2] == [0.0, 0.0, 0.0, 0.0]


@pytest.mark.asyncio
async def test_embed_splits_above_provider_limit() -> None:
    batch_sizes: list[int] = []

    def handler(request: httpx.Request) -> httpx.Response:
        payload = json.loads(request.content)
        batch_sizes.append(len(payload["input"]))
        data = [
            {"object": "embedding", "index": index, "embedding": [0.0] * 4}
            for index in range(len(payload["input"]))
        ]
        return httpx.Response(200, json={"object": "list", "data": data, "model": "test"})

    client = EmbeddingClient(
        make_settings(embedding_batch_size=50),
        transport=httpx.MockTransport(handler),
    )
    try:
        vectors = await client.embed(["text"] * 45)
    finally:
        await client.aclose()

    assert batch_sizes == [20, 20, 5]
    assert len(vectors) == 45


@pytest.mark.asyncio
async def test_embed_rejects_dimension_mismatch() -> None:
    def handler(_: httpx.Request) -> httpx.Response:
        return httpx.Response(
            200,
            json={"data": [{"index": 0, "embedding": [0.1, 0.2]}], "model": "test"},
        )

    client = EmbeddingClient(make_settings(), transport=httpx.MockTransport(handler))
    try:
        with pytest.raises(AppError) as raised:
            await client.embed(["a"])
    finally:
        await client.aclose()

    assert raised.value.code == 3007
    assert raised.value.error_key == "AI_EMBEDDING_FAILED"


@pytest.mark.asyncio
async def test_embed_maps_http_error() -> None:
    client = EmbeddingClient(
        make_settings(),
        transport=httpx.MockTransport(lambda _: httpx.Response(500)),
    )
    try:
        with pytest.raises(AppError) as raised:
            await client.embed(["a"])
    finally:
        await client.aclose()

    assert raised.value.code == 3007


@pytest.mark.asyncio
async def test_embed_rejects_wrong_item_count() -> None:
    client = EmbeddingClient(
        make_settings(),
        transport=httpx.MockTransport(
            lambda _: httpx.Response(
                200,
                json={"data": [{"index": 0, "embedding": [0.0] * 4}], "model": "test"},
            )
        ),
    )
    try:
        with pytest.raises(AppError) as raised:
            await client.embed(["a", "b"])
    finally:
        await client.aclose()

    assert raised.value.code == 3007


class FakeEmbeddingCache:
    def __init__(self) -> None:
        self.values: dict[str, list[float]] = {}

    async def get_many_json(self, keys: list[str]) -> list[list[float] | None]:
        return [self.values.get(key) for key in keys]

    async def set_many_json(
        self,
        values: dict[str, list[float]],
        ttl_seconds: int,
    ) -> None:
        del ttl_seconds
        self.values.update(values)


@pytest.mark.asyncio
async def test_embed_uses_cache_for_repeated_texts() -> None:
    batches: list[list[str]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        payload = json.loads(request.content)
        batches.append(payload["input"])
        data = [
            {"index": index, "embedding": [float(index)] * 4}
            for index in range(len(payload["input"]))
        ]
        return httpx.Response(200, json={"object": "list", "data": data, "model": "test"})

    cache = FakeEmbeddingCache()
    client = EmbeddingClient(
        make_settings(),
        transport=httpx.MockTransport(handler),
        cache=cache,  # type: ignore[arg-type]
    )
    try:
        first = await client.embed(["a", "b"])
        second = await client.embed(["a", "b"])
        third = await client.embed(["a", "c"])
    finally:
        await client.aclose()

    assert first == second
    assert batches == [["a", "b"], ["c"]]
    assert len(third) == 2
    assert len(cache.values) == 3