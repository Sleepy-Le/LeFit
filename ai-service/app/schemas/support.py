from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field


class TitleRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    session_id: int = Field(gt=0)
    question: str = Field(min_length=1, max_length=8000)


class SummaryMessage(BaseModel):
    role: Literal["user", "assistant"]
    content: str = Field(min_length=1, max_length=8000)


class SummaryRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    session_id: int = Field(gt=0)
    previous_summary: str | None = Field(default=None, max_length=300)
    messages: list[SummaryMessage] = Field(min_length=1)