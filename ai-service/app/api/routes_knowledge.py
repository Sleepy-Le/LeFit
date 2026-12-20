from __future__ import annotations

import asyncio
import base64
from dataclasses import asdict
from pathlib import Path

from fastapi import APIRouter, Depends, Request

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import AI_RETRIEVAL_FAILED
from app.retrieval.parser import parse_document
from app.schemas.knowledge import IndexRequest, SearchRequest, ValidateDocumentRequest

router = APIRouter(prefix="/internal/v1/knowledge", dependencies=[Depends(verify_internal_key)])


@router.post("/validate-document")
async def validate_document(payload: ValidateDocumentRequest, request: Request) -> dict:
    try:
        data = base64.b64decode(payload.content_base64, validate=True)
    except Exception:
        return envelope(request, data={"valid": False, "reason": "文档内容编码无效"})
    title = Path(payload.filename).stem or "document"
    try:
        parsed = await asyncio.to_thread(parse_document, data, payload.filename, title)
    except ValueError as exc:
        return envelope(request, data={"valid": False, "reason": str(exc)})
    return envelope(
        request,
        data={"valid": True, "section_count": len(parsed.sections)},
    )


@router.post("/index")
async def index_document(payload: IndexRequest, request: Request) -> dict:
    chunk_count = await request.app.state.knowledge_indexer.index_document(payload)
    return envelope(request, data={"chunk_count": chunk_count})


@router.delete("/documents/{doc_id}")
async def delete_knowledge_vectors(
    doc_id: str,
    request: Request,
    version: int | None = None,
) -> dict:
    try:
        deleted = await asyncio.to_thread(
            request.app.state.knowledge_store.delete_document,
            doc_id,
            version,
        )
    except Exception as exc:
        raise AI_RETRIEVAL_FAILED from exc
    return envelope(request, data={"deleted": deleted})


@router.post("/search")
async def search_knowledge(payload: SearchRequest, request: Request) -> dict:
    outcome = await request.app.state.knowledge_retriever.search(
        payload.query,
        request_id=payload.request_id,
        top_k=payload.top_k,
    )
    return envelope(
        request,
        data={
            "items": [asdict(item) for item in outcome.items],
            "knowledge_version": outcome.knowledge_version,
        },
    )