from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field


class ExerciseGuideDraft(BaseModel):
    schema_version: Literal["1.0"] = "1.0"
    overview: str = Field(min_length=1, max_length=1000)
    equipment_id: int | None = Field(default=None, ge=1)
    preparation_steps: list[str] = Field(min_length=1, max_length=10)
    action_steps: list[str] = Field(min_length=1, max_length=20)
    breathing: str = Field(min_length=1, max_length=500)
    common_mistakes: list[str] = Field(default_factory=list, max_length=20)
    cautions: list[str] = Field(default_factory=list, max_length=20)
    source_chunk_ids: list[str] = Field(default_factory=list, max_length=20)