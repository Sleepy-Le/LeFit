from __future__ import annotations

import base64

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.retrieval.search import RetrievedChunk, SearchOutcome
from app.schemas.intent import IntentDecision


class FakeClassifier:
    async def __call__(self, messages):
        return IntentDecision(intent="general")


class FakeGoClient:
    async def get_ai_context(self, user_id: int, request_id: str) -> None:
        return None

    async def aclose(self) -> None:
        pass


class FakeIndexer:
    def __init__(self) -> None:
        self.request = None

    async def index_document(self, payload):
        self.request = payload
        return 3


class FakeRetriever:
    async def search(self, query: str, request_id: str = "", top_k: int | None = None):
        return SearchOutcome(
            items=[
                RetrievedChunk(
                    chunk_id="chunk-1",
                    doc_id="doc-1",
                    doc_version=1,
                    title="深蹲指南",
                    section_path="深蹲/动作要点",
                    source_name="squat.md",
                    text="膝盖不要内扣",
                    score=0.5,
                    dense_score=0.9,
                    text_score=3.2,
                )
            ],
            knowledge_version=7,
        )


def make_settings() -> Settings:
    return Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-embedding-key",
        checkpointer_backend="memory",
    )


def make_app() -> tuple[TestClient, FakeIndexer]:
    app = create_app(make_settings(), classifier=FakeClassifier(), go_client=FakeGoClient())
    indexer = FakeIndexer()
    app.state.knowledge_indexer = indexer
    app.state.knowledge_retriever = FakeRetriever()
    return TestClient(app), indexer


def payload() -> dict:
    return {
        "request_id": "req-1",
        "doc_id": "doc-1",
        "doc_version": 1,
        "file_id": 7,
        "title": "深蹲指南",
        "source_name": "squat.md",
        "tags": "腿部",
        "published_at": 1700000000,
    }


def test_index_requires_internal_key() -> None:
    client, _ = make_app()
    with client:
        response = client.post("/internal/v1/knowledge/index", json=payload())

    assert response.status_code == 403
    assert response.json()["error_key"] == "AUTH_FORBIDDEN"


def test_index_calls_indexer_and_returns_chunk_count() -> None:
    client, indexer = make_app()
    with client:
        response = client.post(
            "/internal/v1/knowledge/index",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["chunk_count"] == 3
    assert indexer.request is not None
    assert indexer.request.doc_id == "doc-1"


def test_search_returns_sources_and_knowledge_version() -> None:
    client, _ = make_app()
    with client:
        response = client.post(
            "/internal/v1/knowledge/search",
            json={"request_id": "req-1", "query": "膝盖内扣", "top_k": 5},
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["knowledge_version"] == 7
    assert body["data"]["items"][0]["chunk_id"] == "chunk-1"
    assert body["data"]["items"][0]["section_path"] == "深蹲/动作要点"

class FakeStore:
    def __init__(self) -> None:
        self.doc_id = ""
        self.version: int | None = None

    def delete_document(self, doc_id: str, version: int | None = None) -> int:
        self.doc_id = doc_id
        self.version = version
        return 2

    def aclose(self) -> None:
        pass


def test_delete_vectors_calls_store() -> None:
    app = create_app(make_settings(), classifier=FakeClassifier(), go_client=FakeGoClient())
    store = FakeStore()
    app.state.knowledge_store = store

    with TestClient(app) as client:
        response = client.delete(
            "/internal/v1/knowledge/documents/doc-1?version=1",
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["deleted"] == 2
    assert store.doc_id == "doc-1"
    assert store.version == 1


def test_validate_document_accepts_markdown() -> None:
    client, _ = make_app()
    content = base64.b64encode("# 深蹲\n膝盖不要内扣".encode()).decode()
    with client:
        response = client.post(
            "/internal/v1/knowledge/validate-document",
            json={
                "request_id": "req-1",
                "filename": "squat.md",
                "mime_type": "text/markdown",
                "content_base64": content,
            },
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["valid"] is True
    assert body["data"]["section_count"] == 1


def test_validate_document_rejects_invalid_bytes() -> None:
    client, _ = make_app()
    content = base64.b64encode(b"\xff\x00\x01").decode()
    with client:
        response = client.post(
            "/internal/v1/knowledge/validate-document",
            json={
                "request_id": "req-1",
                "filename": "bad.txt",
                "mime_type": "text/plain",
                "content_base64": content,
            },
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["valid"] is False
    assert body["data"]["reason"]
