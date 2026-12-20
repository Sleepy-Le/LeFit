from __future__ import annotations

import asyncio
import time
from typing import Any

from app.clients.embeddings import EmbeddingClient
from app.clients.go_internal import GoInternalClient
from app.clients.postgres import PostgresKnowledgeStore
from app.errors import AI_INDEX_FAILED
from app.retrieval.chunking import chunk_sections
from app.retrieval.parser import parse_document
from app.schemas.knowledge import IndexRequest


class KnowledgeIndexer:
    def __init__(
        self,
        embedding: EmbeddingClient,
        store: PostgresKnowledgeStore,
        go_client: GoInternalClient,
    ) -> None:
        self._embedding = embedding
        self._store = store
        self._go_client = go_client

    async def index_document(self, request: IndexRequest) -> int:
        data = await self._go_client.get_knowledge_file(request.file_id, request.request_id)
        try:
            parsed = await asyncio.to_thread(
                parse_document,
                data,
                request.source_name,
                request.title,
            )
            chunks = chunk_sections(parsed.sections)
        except ValueError as exc:
            raise AI_INDEX_FAILED from exc
        if not chunks:
            raise AI_INDEX_FAILED

        vectors = await self._embedding.embed([chunk.text for chunk in chunks])
        if len(vectors) != len(chunks):
            raise AI_INDEX_FAILED

        published_at = request.published_at or int(time.time())
        rows: list[dict[str, Any]] = []
        for chunk, vector in zip(chunks, vectors, strict=True):
            rows.append(
                {
                    "chunk_id": f"{request.doc_id}:{request.doc_version}:{chunk.chunk_index}",
                    "doc_id": request.doc_id,
                    "doc_version": request.doc_version,
                    "section_path": chunk.section_path,
                    "chunk_index": chunk.chunk_index,
                    "source_name": request.source_name,
                    "published_at": published_at,
                    "tags": request.tags,
                    "text": chunk.text,
                    "dense": vector,
                }
            )
        try:
            await asyncio.to_thread(
                self._store.replace_version,
                request.doc_id,
                request.doc_version,
                rows,
            )
        except Exception as exc:
            raise AI_INDEX_FAILED from exc
        return len(rows)