from __future__ import annotations

import json
from datetime import datetime
from typing import Any

from langchain_core.messages import HumanMessage

from app.agents.common import AgentOutput, build_agent_messages, invoke_structured
from app.agents.recall import SHANGHAI
from app.errors import AI_INVALID_OUTPUT
from app.schemas.nutrition_agent import NutritionDraft


class NutritionAgent:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(NutritionDraft, method="function_calling")

    async def run(self, state: dict[str, Any]) -> AgentOutput:
        messages = build_agent_messages("nutrition", state)
        vision = state.get("vision_result")
        if vision:
            messages.insert(
                1,
                HumanMessage(
                    content=(
                        "图片识别结果（唯一事实来源，不得修改或新增）："
                        + json.dumps(vision, ensure_ascii=False)
                    )
                ),
            )
        draft = await invoke_structured(self._chain, NutritionDraft, messages)
        if draft.needs_clarification:
            question = (draft.clarification_question or "").strip()
            return AgentOutput(
                content=question,
                needs_clarification=True,
                clarification_question=question,
            )
        content = draft.content.strip()
        if draft.mode == "planning" and draft.plan:
            profile = state.get("profile") or {}
            keys = ("birth_year", "height_cm", "current_weight_kg")
            if (
                not all(profile.get(k) for k in keys)
                or profile.get("gender") not in {"male", "female"}
                or profile.get("injury_status", "unconfirmed") == "unconfirmed"
            ):
                question = "请先在档案中确认伤病状态、出生年份、身高、体重及适用的公式参数。"
                return AgentOutput(
                    content=question, needs_clarification=True, clarification_question=question
                )
            plan = draft.plan
            if (
                plan.activity_factor not in {1.2, 1.375, 1.55, 1.725}
                or sum(m.calories_kcal for m in plan.meal_distribution)
                != plan.daily_calories_target_kcal
                or sum(m.protein_g for m in plan.meal_distribution) != plan.daily_protein_target_g
            ):
                raise AI_INVALID_OUTPUT
            age = datetime.now(SHANGHAI).year - profile["birth_year"]
            adjustment = 5 if profile["gender"] == "male" else -161
            weight, height = profile["current_weight_kg"], profile["height_cm"]
            bmr = round(10 * weight + 6.25 * height - 5 * age + adjustment)
            total = round(bmr * plan.activity_factor)
            draft.plan = type(plan).model_validate(
                {
                    **plan.model_dump(),
                    "bmr_kcal": bmr,
                    "tdee_kcal": total,
                    "calculation": [
                        f"BMR ≈ 10 × {weight} + 6.25 × {height} − 5 × {age} {adjustment:+} = {bmr}",
                        f"TDEE ≈ {bmr} × {plan.activity_factor} ≈ {total}（活动系数为估计值）",
                    ],
                }
            )
            content = "请核对下方估算依据、建议目标和分餐安排，再决定是否采用。"
        structured: dict[str, Any] = {
            "mode": draft.mode,
            "items": (vision or {}).get("items", []),
            "total_calories_min": (vision or {}).get("total_calories_min", 0),
            "total_calories_max": (vision or {}).get("total_calories_max", 0),
            "protein_g_min": (vision or {}).get("protein_g_min"),
            "protein_g_max": (vision or {}).get("protein_g_max"),
            "carbs_g_min": (vision or {}).get("carbs_g_min"),
            "carbs_g_max": (vision or {}).get("carbs_g_max"),
            "fat_g_min": (vision or {}).get("fat_g_min"),
            "fat_g_max": (vision or {}).get("fat_g_max"),
            "assumptions": draft.assumptions,
            "plan": draft.plan.model_dump(mode="json")
            if draft.mode == "planning" and draft.plan
            else None,
        }
        return AgentOutput(content=content, structured=structured)
