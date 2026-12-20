from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, Field


class ActionPoint(BaseModel):
    title: str = Field(default="", max_length=255)
    section_path: str = Field(default="", max_length=512)
    text: str = Field(min_length=1, max_length=2000)


class PoseCommentRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    action_type: Literal["squat", "pushup", "plank"]
    view_angle: Literal["front", "side", "top"]
    rule_version: str = Field(min_length=1, max_length=32)
    stats: dict[str, Any]
    profile: dict[str, Any]
    action_points: list[ActionPoint] = Field(default_factory=list, max_length=5)


class PoseCommentDraft(BaseModel):
    summary: str = Field(min_length=1, max_length=500)
    main_issues: list[str] = Field(default_factory=list, max_length=2)
    suggestions: list[str] = Field(default_factory=list, max_length=2)
    next_session_advice: str = Field(min_length=1, max_length=500)