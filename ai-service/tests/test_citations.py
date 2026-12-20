from __future__ import annotations

from app.retrieval.citations import build_sources
from app.retrieval.search import RetrievedChunk


def test_build_sources_uses_retrieval_fields_only() -> None:
    item = RetrievedChunk(
        chunk_id="doc-1:1:2",
        doc_id="doc-1",
        doc_version=1,
        title="深蹲指南",
        section_path="深蹲指南 / 常见错误",
        source_name="squat.md",
        text="膝盖内扣是常见错误。" * 30,
        score=0.0325,
        dense_score=0.672,
        text_score=1.36,
    )

    sources = build_sources([item])

    assert len(sources) == 1
    assert sources[0]["source_type"] == "knowledge"
    assert sources[0]["source_id"] == "doc-1:1:2"
    assert sources[0]["doc_id"] == "doc-1"
    assert sources[0]["section_path"] == "深蹲指南 / 常见错误"
    assert sources[0]["title"] == "深蹲指南"
    assert sources[0]["snippet"].startswith("膝盖内扣")
    assert len(sources[0]["snippet"]) == 200
    assert sources[0]["url"] is None
    assert sources[0]["score"] == 0.0325


def test_build_sources_falls_back_to_source_name() -> None:
    item = RetrievedChunk(
        chunk_id="doc-1:1:0",
        doc_id="doc-1",
        doc_version=1,
        title="",
        section_path="",
        source_name="squat.md",
        text="text",
        score=0.1,
        dense_score=None,
        text_score=None,
    )

    assert build_sources([item])[0]["title"] == "squat.md"