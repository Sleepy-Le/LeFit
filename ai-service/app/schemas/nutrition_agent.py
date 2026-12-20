from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, model_validator


class MealSlot(BaseModel):
    meal: str = Field(min_length=1, max_length=32)
    calories_kcal: int = Field(ge=0, le=5000)
    protein_g: int = Field(ge=0, le=500)


class NutritionPlanDraft(BaseModel):
    formula: Literal["Mifflin-St Jeor"]
    bmr_kcal: int = Field(ge=500, le=6000)
    activity_factor: float = Field(ge=1, le=2.5)
    tdee_kcal: int = Field(ge=500, le=10000)
    daily_calories_target_kcal: int = Field(ge=500, le=10000)
    daily_protein_target_g: int = Field(ge=0, le=500)
    meal_distribution: list[MealSlot] = Field(min_length=1, max_length=6)
    calculation: list[str] = Field(min_length=1, max_length=20)


class NutritionDraft(BaseModel):
    mode: Literal["food_analysis", "planning", "general"]
    content: str = Field(min_length=1, max_length=6000)
    assumptions: list[str] = Field(default_factory=list, max_length=20)
    plan: NutritionPlanDraft | None = None
    needs_clarification: bool = False
    clarification_question: str | None = Field(default=None, max_length=500)

    @model_validator(mode="after")
    def validate_fields(self) -> NutritionDraft:
        if self.needs_clarification:
            if not (self.clarification_question or "").strip():
                raise ValueError("needs_clarification requires clarification_question")
            return self
        if self.mode == "planning" and self.plan is None:
            raise ValueError("planning mode requires a plan")
        return self