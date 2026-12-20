from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, model_validator

IntentName = Literal[
    "general",
    "training_plan",
    "nutrition",
    "exercise_guide",
    "risk_check",
]


class IntentDecision(BaseModel):
    intent: IntentName
    needs_clarification: bool = False
    clarification_question: str | None = Field(default=None, max_length=500)
    reason: str = Field(default="", max_length=500)

    @model_validator(mode="after")
    def validate_clarification(self) -> IntentDecision:
        question = (self.clarification_question or "").strip()
        if self.needs_clarification and not question:
            raise ValueError("needs_clarification requires clarification_question")
        if not self.needs_clarification:
            self.clarification_question = None
        elif self.clarification_question is not None:
            self.clarification_question = question
        return self