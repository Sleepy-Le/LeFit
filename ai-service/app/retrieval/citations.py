from __future__ import annotations

from typing import Any

from app.retrieval.search import RetrievedChunk


def build_sources(items: list[RetrievedChunk]) -> list[dict[str, Any]]:
    return [
        {
            "source_type": "knowledge",
            "source_id": item.chunk_id,
            "doc_id": item.doc_id,
            "section_path": item.section_path,
            "title": item.title or item.source_name,
            "snippet": item.text[:200],
            "url": None,
            "score": item.score,
        }
        for item in items
    ]