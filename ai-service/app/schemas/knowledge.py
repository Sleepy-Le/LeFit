from __future__ import annotations

from pydantic import BaseModel, Field


class IndexRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    doc_id: str = Field(min_length=1, max_length=64)
    doc_version: int = Field(gt=0)
    file_id: int = Field(gt=0)
    title: str = Field(min_length=1, max_length=255)
    source_name: str = Field(min_length=1, max_length=512)
    tags: str = Field(default="", max_length=512)
    published_at: int = Field(default=0, ge=0)


class IndexResponse(BaseModel):
    chunk_count: int = Field(ge=0)


class ValidateDocumentRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    filename: str = Field(min_length=1, max_length=255)
    mime_type: str = Field(min_length=1, max_length=100)
    content_base64: str = Field(min_length=1, max_length=28_000_000)


class SearchRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    query: str = Field(min_length=1, max_length=8000)
    top_k: int | None = Field(default=None, ge=1, le=50)


class SearchItem(BaseModel):
    chunk_id: str
    doc_id: str
    doc_version: int
    title: str
    section_path: str
    source_name: str
    text: str
    score: float
    dense_score: float | None = None
    text_score: float | None = None


class SearchResponse(BaseModel):
    items: list[SearchItem]
    knowledge_version: int