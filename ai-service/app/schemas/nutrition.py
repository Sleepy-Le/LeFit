from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field, model_validator


class NutritionItem(BaseModel):
    item_key: str = Field(default="", max_length=32)
    name: str = Field(min_length=1, max_length=100)
    category: Literal["food", "non_food"]
    portion_value: float | None = Field(default=None, gt=0)
    portion_unit: str | None = Field(default=None, max_length=32)
    calories_min: int | None = Field(default=None, ge=0)
    calories_max: int | None = Field(default=None, ge=0)
    protein_g_min: float | None = Field(default=None, ge=0)
    protein_g_max: float | None = Field(default=None, ge=0)
    carbs_g_min: float | None = Field(default=None, ge=0)
    carbs_g_max: float | None = Field(default=None, ge=0)
    fat_g_min: float | None = Field(default=None, ge=0)
    fat_g_max: float | None = Field(default=None, ge=0)
    confidence: float | None = Field(default=None, ge=0, le=1)
    basis: str = Field(default="", max_length=500)
    source_type: Literal["knowledge", "model_estimate"] = "model_estimate"
    source_ref: str | None = Field(default=None, max_length=255)

    @model_validator(mode="after")
    def validate_ranges(self) -> NutritionItem:
        if self.category == "non_food":
            for value in (
                self.calories_min,
                self.calories_max,
                self.protein_g_min,
                self.protein_g_max,
                self.carbs_g_min,
                self.carbs_g_max,
                self.fat_g_min,
                self.fat_g_max,
            ):
                if value is not None:
                    raise ValueError("non_food items must not carry nutrition values")
            return self
        if self.calories_min is None or self.calories_max is None:
            raise ValueError("food items require a calorie range")
        if self.calories_min > self.calories_max:
            raise ValueError("calories_min must not exceed calories_max")
        for low, high, name in (
            (self.protein_g_min, self.protein_g_max, "protein"),
            (self.carbs_g_min, self.carbs_g_max, "carbs"),
            (self.fat_g_min, self.fat_g_max, "fat"),
        ):
            if (low is None) != (high is None):
                raise ValueError(f"{name} requires both bounds or neither")
            if low is not None and high is not None and low > high:
                raise ValueError(f"{name}_g_min must not exceed {name}_g_max")
        return self


class NutritionRecognition(BaseModel):
    items: list[NutritionItem] = Field(default_factory=list, max_length=20)
    assumptions: list[str] = Field(default_factory=list, max_length=20)
    needs_clarification: bool = False
    clarification_question: str | None = Field(default=None, max_length=500)

    @model_validator(mode="after")
    def validate_clarification(self) -> NutritionRecognition:
        keys = [item.item_key.strip() or str(i) for i, item in enumerate(self.items)]
        if len(set(keys)) != len(keys):
            raise ValueError("duplicate item key")
        if self.needs_clarification and not (self.clarification_question or "").strip():
            raise ValueError("needs_clarification requires clarification_question")
        if not self.needs_clarification:
            self.clarification_question = None
        return self

    def totals(self) -> dict[str, float | int | None]:
        foods = [item for item in self.items if item.category == "food"]
        return {
            "total_calories_min": sum(item.calories_min or 0 for item in foods),
            "total_calories_max": sum(item.calories_max or 0 for item in foods),
            "protein_g_min": _sum_optional(item.protein_g_min for item in foods),
            "protein_g_max": _sum_optional(item.protein_g_max for item in foods),
            "carbs_g_min": _sum_optional(item.carbs_g_min for item in foods),
            "carbs_g_max": _sum_optional(item.carbs_g_max for item in foods),
            "fat_g_min": _sum_optional(item.fat_g_min for item in foods),
            "fat_g_max": _sum_optional(item.fat_g_max for item in foods),
        }


def _sum_optional(values) -> float | None:
    present = list(values)
    if not present or None in present:
        return None
    return round(sum(present), 1)