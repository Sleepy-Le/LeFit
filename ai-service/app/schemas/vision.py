from __future__ import annotations

from pydantic import BaseModel, Field


class VisionRecognizeRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    file_id: int = Field(gt=0)
    mime_type: str = Field(min_length=1, max_length=100)
    width: int = Field(ge=0)
    height: int = Field(ge=0)
    question: str = Field(default="", max_length=2000)