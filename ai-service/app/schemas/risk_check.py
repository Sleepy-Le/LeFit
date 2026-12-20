from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, model_validator

RiskLevel = Literal["low", "medium", "high", "contraindicated"]


class RiskReasonDraft(BaseModel):
    text: str = Field(min_length=1, max_length=500)


class RiskReason(BaseModel):
    text: str = Field(min_length=1, max_length=500)
    rule_id: str | None = Field(default=None, max_length=64)
    chunk_id: str | None = Field(default=None, max_length=128)


class RiskSource(BaseModel):
    kind: Literal["rule", "knowledge"]
    rule_id: str | None = Field(default=None, max_length=64)
    rule_version: str | None = Field(default=None, max_length=32)
    doc_id: str | None = Field(default=None, max_length=64)
    chunk_id: str | None = Field(default=None, max_length=128)
    title: str | None = Field(default=None, max_length=255)
    section_path: str | None = Field(default=None, max_length=1024)

    @model_validator(mode="after")
    def require_real_source(self) -> RiskSource:
        if self.kind == "rule" and not (self.rule_id or "").strip():
            raise ValueError("rule source requires rule_id")
        if self.kind == "knowledge" and not (
            (self.chunk_id or "").strip() and (self.doc_id or "").strip()
        ):
            raise ValueError("knowledge source requires doc_id and chunk_id")
        return self


class AlternativeExercise(BaseModel):
    name: str = Field(min_length=1, max_length=100)
    reason: str = Field(min_length=1, max_length=500)


class RiskCheckDraft(BaseModel):
    schema_version: Literal["1.0"] = "1.0"
    summary: str = Field(min_length=1, max_length=1000)
    level: RiskLevel
    reasons: list[RiskReasonDraft] = Field(min_length=1, max_length=10)
    alternatives: list[AlternativeExercise] = Field(default_factory=list, max_length=10)
    see_doctor: bool = False