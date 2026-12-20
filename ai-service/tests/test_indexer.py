from __future__ import annotations

import pytest

from app.errors import AppError
from app.retrieval.indexer import KnowledgeIndexer
from app.schemas.knowledge import IndexRequest


class FakeEmbedding:
    def __init__(self, vectors: list[list[float]] | None = None) -> None:
        self.vectors = vectors
        self.texts: list[str] = []

    async def embed(self, texts: list[str]) -> list[list[float]]:
        self.texts = texts
        if self.vectors is not None:
            return self.vectors
        return [[0.1, 0.2] for _ in texts]


class FakeStore:
    def __init__(self) -> None:
        self.rows: list[dict] = []
        self.doc_id = ""
        self.version = 0

    def replace_version(self, doc_id: str, version: int, rows: list[dict]) -> None:
        self.doc_id = doc_id
        self.version = version
        self.rows = rows


class FakeGoClient:
    def __init__(self, data: bytes = b"# squat\n\nkeep knees out.\n") -> None:
        self.data = data
        self.file_id = 0

    async def get_knowledge_file(self, file_id: int, request_id: str) -> bytes:
        self.file_id = file_id
        return self.data


def make_request(**overrides) -> IndexRequest:
    values = {
        "request_id": "req-1",
        "doc_id": "doc-1",
        "doc_version": 1,
        "file_id": 7,
        "title": "深蹲指南",
        "source_name": "squat.md",
        "tags": "腿部",
        "published_at": 1700000000,
    }
    values.update(overrides)
    return IndexRequest(**values)


@pytest.mark.asyncio
async def test_indexer_embeds_chunks_and_writes_deterministic_ids() -> None:
    embedding = FakeEmbedding()
    store = FakeStore()
    go_client = FakeGoClient()
    indexer = KnowledgeIndexer(embedding, store, go_client)

    count = await indexer.index_document(make_request())

    assert go_client.file_id == 7
    assert count == len(store.rows) == len(embedding.texts)
    assert store.doc_id == "doc-1"
    assert store.version == 1
    assert store.rows[0]["chunk_id"] == "doc-1:1:0"
    assert store.rows[0]["text"] == embedding.texts[0]
    assert store.rows[0]["dense"] == [0.1, 0.2]
    assert store.rows[0]["tags"] == "腿部"
    assert store.rows[0]["published_at"] == 1700000000


@pytest.mark.asyncio
async def test_indexer_maps_parse_failure() -> None:
    indexer = KnowledgeIndexer(FakeEmbedding(), FakeStore(), FakeGoClient(data=b"\xff\xfe"))

    with pytest.raises(AppError) as raised:
        await indexer.index_document(make_request())

    assert raised.value.code == 3009
    assert raised.value.error_key == "AI_INDEX_FAILED"


@pytest.mark.asyncio
async def test_indexer_rejects_embedding_count_mismatch() -> None:
    indexer = KnowledgeIndexer(FakeEmbedding(vectors=[]), FakeStore(), FakeGoClient())

    with pytest.raises(AppError) as raised:
        await indexer.index_document(make_request())

    assert raised.value.code == 3009