from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, model_validator


class TrainingExercise(BaseModel):
    name: str = Field(min_length=1, max_length=100)
    exercise_id: int | None = Field(default=None, ge=1, le=9007199254740991, strict=True)
    equipment_id: int | None = Field(default=None, ge=1)
    sets: int = Field(ge=1, le=20)
    reps: str | None = Field(default=None, max_length=50)
    duration_seconds: int | None = Field(default=None, ge=5, le=7200)
    rpe: float = Field(ge=1, le=10)
    rest_seconds: int = Field(ge=0, le=600)
    replaced_from: str | None = Field(default=None, max_length=100)
    replacement_reason: str | None = Field(default=None, max_length=500)

    @model_validator(mode="after")
    def require_reps_or_duration(self) -> TrainingExercise:
        reps = (self.reps or "").strip()
        if not reps and self.duration_seconds is None:
            raise ValueError("each exercise requires reps or duration_seconds")
        if reps:
            self.reps = reps
        return self


class TrainingDay(BaseModel):
    day_index: int = Field(ge=1, le=14)
    focus: str = Field(min_length=1, max_length=100)
    exercises: list[TrainingExercise] = Field(min_length=1, max_length=20)


class TrainingPlanDraft(BaseModel):
    schema_version: Literal["1.0"] = "1.0"
    cycle_weeks: int = Field(ge=1, le=52)
    split_type: str = Field(min_length=1, max_length=100)
    days: list[TrainingDay] = Field(min_length=1, max_length=14)
    progression: str = Field(min_length=1, max_length=2000)
    cautions: list[str] = Field(default_factory=list, max_length=20)
    explanation: str = Field(min_length=1, max_length=4000)
    rule_version: str | None = Field(default=None, max_length=32)
    source_chunk_ids: list[str] = Field(default_factory=list, max_length=20)