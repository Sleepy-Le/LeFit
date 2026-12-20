from __future__ import annotations

from datetime import date as CalendarDate
from datetime import datetime
from typing import Literal

from pydantic import BaseModel, Field, model_validator


class HistoryMessage(BaseModel):
    message_id: str
    role: Literal["user", "assistant"]
    content: str
    created_at: datetime | None = None


class ResourceFacts(BaseModel, extra="forbid"):
    kind: Literal["journal", "equipment", "cycle", "pose"]
    id: int = Field(gt=0, le=9007199254740991, strict=True)
    date: CalendarDate
    summary: str = Field(min_length=1, max_length=1200)


class ChatStreamRequest(BaseModel):
    resource: ResourceFacts | None = None
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    session_id: int = Field(gt=0)
    thread_id: str = Field(min_length=1, max_length=64)
    user_message_id: str = Field(min_length=1, max_length=64)
    assistant_message_id: str = Field(min_length=1, max_length=64)
    question: str = Field(default="", max_length=8000)
    equipment_id: int | None = Field(default=None, gt=0)
    image_file_id: int | None = Field(default=None, gt=0)
    history_summary: str | None = Field(default=None, max_length=300)
    history: list[HistoryMessage] = Field(default_factory=list)

    @property
    def intent_question(self) -> str:
        if self.question.strip():
            return self.question.strip()
        return "请描述这张图片。"

    @model_validator(mode="after")
    def require_text_or_image(self) -> ChatStreamRequest:
        if self.resource and (self.image_file_id or self.equipment_id):
            raise ValueError("conflicting references")
        if not self.question.strip() and self.image_file_id is None:
            raise ValueError("question or image_file_id is required")
        return self
