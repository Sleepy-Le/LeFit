from __future__ import annotations

import asyncio

import pytest

from app.config import Settings
from app.retrieval.search import KnowledgeRetriever, RetrievedChunk, SearchOutcome


class FakeEmbedding:
    def __init__(self) -> None:
        self.calls = 0

    async def embed(self, texts: list[str]) -> list[list[float]]:
        self.calls += 1
        return [[0.1, 0.2, 0.3, 0.4] for _ in texts]


class FakeStore:
    def __init__(self) -> None:
        self.dense: list[dict] = []
        self.text: list[dict] = []

    def search_dense(self, vector: list[float], limit: int) -> list[dict]:
        return self.dense[:limit]

    def search_fulltext(self, query: str, limit: int) -> list[dict]:
        return self.text[:limit]


class FakeGoClient:
    def __init__(self, documents: list[dict], version: int = 7) -> None:
        self.documents = documents
        self.version = version

    async def get_knowledge_state(self, request_id: str) -> dict:
        return {"version": self.version, "documents": self.documents}


def make_settings(**overrides) -> Settings:
    values = {
        "internal_secret": "x" * 32,
        "model_api_key": "test-key",
        "retrieval_min_similarity": 0.35,
        "retrieval_rrf_k": 60,
        "retrieval_top_k": 5,
        "retrieval_dense_limit": 20,
        "retrieval_fulltext_limit": 20,
    }
    values.update(overrides)
    return Settings(_env_file=None, **values)


def dense_hit(chunk_id: str, score: float, doc_id: str, version: int = 1) -> dict:
    return {
        "chunk_id": chunk_id,
        "doc_id": doc_id,
        "doc_version": version,
        "section_path": f"section/{chunk_id}",
        "source_name": "source.md",
        "text": f"text-{chunk_id}",
        "dense_score": score,
    }


def text_hit(chunk_id: str, score: float, doc_id: str, version: int = 1) -> dict:
    return {
        "chunk_id": chunk_id,
        "doc_id": doc_id,
        "doc_version": version,
        "section_path": f"section/{chunk_id}",
        "source_name": "source.md",
        "text": f"text-{chunk_id}",
        "text_score": score,
    }


@pytest.mark.asyncio
async def test_rrf_prefers_chunk_in_both_lists_and_filters_versions() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("c1", 0.9, "d1"), dense_hit("c2", 0.8, "d1")]
    store.text = [text_hit("c2", 5.0, "d1"), text_hit("c3", 4.0, "d1")]
    go_client = FakeGoClient([
        {"doc_id": "d1", "title": "深蹲指南", "version": 1},
        {"doc_id": "d2", "title": "卧推指南", "version": 1},
    ])
    retriever = KnowledgeRetriever(make_settings(), embedding, store, go_client)

    outcome = await retriever.search("膝盖内扣", request_id="req-1")

    assert outcome.knowledge_version == 7
    assert [item.chunk_id for item in outcome.items] == ["c2", "c1", "c3"]
    assert outcome.items[0].title == "深蹲指南"
    assert outcome.items[0].dense_score == 0.8
    assert outcome.items[0].text_score == 5.0
    assert outcome.items[1].dense_score == 0.9
    assert outcome.items[1].text_score is None


@pytest.mark.asyncio
async def test_version_filter_drops_old_and_unpublished_documents() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("old", 0.9, "d1", version=1), dense_hit("new", 0.8, "d1", version=2)]
    store.text = [text_hit("deleted", 5.0, "d2", version=1)]
    go_client = FakeGoClient([{"doc_id": "d1", "version": 2}])
    retriever = KnowledgeRetriever(make_settings(), embedding, store, go_client)

    outcome = await retriever.search("深蹲", request_id="req-1")

    assert [item.chunk_id for item in outcome.items] == ["new"]


@pytest.mark.asyncio
async def test_threshold_returns_no_results() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("c1", 0.1, "d1")]
    store.text = []
    go_client = FakeGoClient([{"doc_id": "d1", "version": 1}])
    retriever = KnowledgeRetriever(make_settings(), embedding, store, go_client)

    outcome = await retriever.search("天气", request_id="req-1")

    assert outcome.items == []


@pytest.mark.asyncio
async def test_low_dense_but_text_hit_is_kept() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("c1", 0.1, "d1")]
    store.text = [text_hit("c1", 0.8, "d1")]
    go_client = FakeGoClient([{"doc_id": "d1", "version": 1}])
    retriever = KnowledgeRetriever(make_settings(), embedding, store, go_client)

    outcome = await retriever.search("深蹲", request_id="req-1")

    assert [item.chunk_id for item in outcome.items] == ["c1"]


@pytest.mark.asyncio
async def test_empty_published_set_skips_embedding_and_search() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    retriever = KnowledgeRetriever(make_settings(), embedding, store, FakeGoClient([]))

    outcome = await retriever.search("深蹲", request_id="req-1")

    assert outcome.items == []
    assert outcome.knowledge_version == 7
    assert embedding.calls == 0


@pytest.mark.asyncio
async def test_search_outcome_serializes_expected_fields() -> None:
    item = RetrievedChunk(
        chunk_id="c1",
        doc_id="d1",
        doc_version=1,
        title="深蹲指南",
        section_path="深蹲/错误",
        source_name="squat.md",
        text="膝盖内扣",
        score=0.5,
        dense_score=0.9,
        text_score=None,
    )
    outcome = SearchOutcome(items=[item], knowledge_version=1)

    assert outcome.items[0].chunk_id == "c1"
    assert outcome.items[0].score == 0.5


@pytest.mark.asyncio
async def test_cache_hit_skips_embedding_and_version_change_invalidates() -> None:
    from app.retrieval.cache import TTLCache

    class Clock:
        value = 0.0

        def __call__(self) -> float:
            return self.value

    clock = Clock()
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("c1", 0.9, "d1")]
    go_client = FakeGoClient([{"doc_id": "d1", "title": "深蹲指南", "version": 1}])
    retriever = KnowledgeRetriever(
        make_settings(),
        embedding,
        store,
        go_client,
        cache=TTLCache(60, clock=clock),
    )

    await retriever.search("深蹲", request_id="req-1")
    await retriever.search("深蹲", request_id="req-2")
    assert embedding.calls == 1

    go_client.documents = [{"doc_id": "d1", "title": "深蹲指南", "version": 2}]
    go_client.version = 8
    await retriever.search("深蹲", request_id="req-3")
    assert embedding.calls == 2


class FakeJSONCache:
    def __init__(self) -> None:
        self.values: dict[str, dict] = {}

    async def get_json(self, key: str) -> dict | None:
        return self.values.get(key)

    async def set_json(self, key: str, value: dict, ttl_seconds: int) -> None:
        del ttl_seconds
        self.values[key] = value


@pytest.mark.asyncio
async def test_cache_singleflight_runs_embedding_once() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    store.dense = [dense_hit("c1", 0.9, "d1")]
    go_client = FakeGoClient([{"doc_id": "d1", "title": "深蹲指南", "version": 1}])
    cache = FakeJSONCache()
    retriever = KnowledgeRetriever(
        make_settings(),
        embedding,
        store,
        go_client,
        cache=cache,
    )

    outcomes = await asyncio.gather(
        *[retriever.search("深蹲", request_id=f"req-{index}") for index in range(10)]
    )

    assert embedding.calls == 1
    assert all(outcome.items[0].chunk_id == "c1" for outcome in outcomes)
    assert len(cache.values) == 1