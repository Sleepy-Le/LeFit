from __future__ import annotations

from app.agents.nutrition import NutritionAgent
from app.schemas.nutrition_agent import MealSlot, NutritionDraft, NutritionPlanDraft


class FakeChain:
    def __init__(self, draft: NutritionDraft) -> None:
        self.draft = draft
        self.messages = None

    async def ainvoke(self, messages):
        self.messages = messages
        return self.draft


class FakeLLM:
    def __init__(self, draft: NutritionDraft) -> None:
        self.chain = FakeChain(draft)

    def with_structured_output(self, schema, method=None):
        assert schema is NutritionDraft
        return self.chain


def vision_payload() -> dict:
    return {
        "items": [
            {
                "item_key": "0",
                "name": "米饭",
                "category": "food",
                "calories_min": 170,
                "calories_max": 200,
            }
        ],
        "total_calories_min": 170,
        "total_calories_max": 200,
        "protein_g_min": 3.5,
        "protein_g_max": 4.5,
        "carbs_g_min": 37.0,
        "carbs_g_max": 43.0,
        "fat_g_min": 0.4,
        "fat_g_max": 0.8,
        "assumptions": ["按熟米饭估算"],
    }


async def test_food_analysis_uses_vision_items_verbatim() -> None:
    draft = NutritionDraft(
        mode="food_analysis",
        content="这份米饭约 170–200 千卡。",
        assumptions=["未识别到烹饪用油"],
    )
    agent = NutritionAgent(FakeLLM(draft))

    output = await agent.run(
        {
            "question": "这碗饭多少热量",
            "profile": None,
            "vision_result": vision_payload(),
            "history": [],
        }
    )

    assert output.structured is not None
    assert output.structured["items"] == vision_payload()["items"]
    assert output.structured["total_calories_min"] == 170
    assert output.structured["plan"] is None
    assert "170" in output.content


async def test_planning_returns_formula_and_targets() -> None:
    plan = NutritionPlanDraft(
        formula="Mifflin-St Jeor",
        bmr_kcal=1700,
        activity_factor=1.375,
        tdee_kcal=2338,
        daily_calories_target_kcal=2000,
        daily_protein_target_g=130,
        meal_distribution=[
            MealSlot(meal="早餐", calories_kcal=500, protein_g=30),
            MealSlot(meal="午餐", calories_kcal=800, protein_g=50),
            MealSlot(meal="晚餐", calories_kcal=700, protein_g=50),
        ],
        calculation=["BMR = 10×70 + 6.25×175 − 5×30 + 5 = 1700", "TDEE = 1700×1.375"],
    )
    draft = NutritionDraft(mode="planning", content="建议如下。", plan=plan)
    agent = NutritionAgent(FakeLLM(draft))

    output = await agent.run(
        {
            "question": "给我一份减脂饮食计划",
            "profile": {
                "profile_completed": True,
                "goal": "fat_loss",
                "experience_level": "beginner",
                "weekly_training_days": 3,
                "injury_status": "none",
                "birth_year": 1996,
                "gender": "male",
                "current_weight_kg": 70,
                "height_cm": 175,
            },
            "history": [],
        }
    )

    assert output.structured is not None
    assert output.structured["mode"] == "planning"
    assert output.structured["plan"]["formula"] == "Mifflin-St Jeor"
    assert output.structured["plan"]["daily_calories_target_kcal"] == 2000
    from datetime import datetime

    from app.agents.recall import SHANGHAI

    bmr = round(700 + 6.25 * 175 - 5 * (datetime.now(SHANGHAI).year - 1996) + 5)
    assert output.structured["plan"]["bmr_kcal"] == bmr
    assert output.structured["plan"]["tdee_kcal"] == round(bmr * 1.375)
    assert output.structured["items"] == []


async def test_agent_returns_clarification_without_structured() -> None:
    draft = NutritionDraft(
        mode="planning",
        content="请先补充信息。",
        needs_clarification=True,
        clarification_question="你的训练目标是什么？",
    )
    agent = NutritionAgent(FakeLLM(draft))

    output = await agent.run({"question": "给我一份饮食计划", "history": []})

    assert output.needs_clarification is True
    assert output.clarification_question == "你的训练目标是什么？"
    assert output.structured is None
