from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.agents.exercise_guide import ExerciseGuideAgent
from app.agents.plan import TrainingPlanAgent
from app.agents.risk_check import RiskCheckAgent
from app.schemas.exercise_guide import ExerciseGuideDraft
from app.schemas.plan import TrainingDay, TrainingExercise, TrainingPlanDraft
from app.schemas.risk_check import (
    AlternativeExercise,
    RiskCheckDraft,
    RiskReasonDraft,
    RiskSource,
)


class FakeStructuredChain:
    def __init__(self, result) -> None:
        self.result = result
        self.messages = None

    async def ainvoke(self, messages):
        self.messages = messages
        return self.result


class FakeLLM:
    def __init__(self, result) -> None:
        self.result = result
        self.schema = None
        self.chain = None

    def with_structured_output(self, schema, method=None):
        self.schema = schema
        self.chain = FakeStructuredChain(self.result)
        return self.chain


def state(question: str = "怎么练？", profile: dict | None = None) -> dict:
    return {
        "question": question,
        "profile": profile
        or {
            "profile_completed": True,
            "experience_level": "beginner",
            "goal": "fat_loss",
            "weekly_training_days": 3,
            "session_duration_min": 45,
            "injury_status": "none",
        },
        "history": [],
        "history_summary": None,
    }


def plan_draft() -> TrainingPlanDraft:
    return TrainingPlanDraft(
        cycle_weeks=4,
        split_type="上下肢分化",
        days=[
            TrainingDay(
                day_index=1,
                focus="下肢",
                exercises=[
                    TrainingExercise(
                        name="高脚杯深蹲",
                        sets=3,
                        reps="8-12",
                        rpe=7,
                        rest_seconds=90,
                    )
                ],
            )
        ],
        progression="每周增加 1 组",
        cautions=["膝痛加重时停止"],
        explanation="先安排下肢基础动作，再逐步增加组数。",
    )


@pytest.mark.asyncio
async def test_training_plan_agent_returns_structured_draft_without_explanation() -> None:
    llm = FakeLLM(plan_draft())
    output = await TrainingPlanAgent(llm).run(state())

    assert llm.schema is TrainingPlanDraft
    assert output.content == "先安排下肢基础动作，再逐步增加组数。"
    assert output.structured is not None
    assert "explanation" not in output.structured
    assert output.structured["cycle_weeks"] == 4
    assert output.structured["source_chunk_ids"] == []
    assert "rule_version" not in output.structured
    assert output.structured["days"][0]["exercises"][0]["sets"] == 3


def test_training_exercise_requires_reps_or_duration() -> None:
    with pytest.raises(ValidationError):
        TrainingExercise(name="平板支撑", sets=3, rpe=7, rest_seconds=60)


@pytest.mark.asyncio
async def test_exercise_guide_agent_composes_content_and_strips_invented_equipment() -> None:
    draft = ExerciseGuideDraft(
        overview="深蹲是下肢基础动作。",
        equipment_id=99,
        preparation_steps=["双脚与肩同宽"],
        action_steps=["屈髋下蹲", "站起"],
        breathing="下蹲吸气，站起呼气",
        common_mistakes=["膝盖内扣"],
        cautions=["膝痛时停止"],
    )
    output = await ExerciseGuideAgent(FakeLLM(draft)).run(state("深蹲怎么做"))

    assert output.structured is not None
    assert "overview" not in output.structured
    assert "equipment_id" not in output.structured
    assert output.structured["source_chunk_ids"] == []
    assert "准备" in output.content
    assert "深蹲是下肢基础动作。" in output.content
    assert "膝盖内扣" in output.content


@pytest.mark.asyncio
async def test_risk_check_agent_keeps_level_and_strips_unverified_sources() -> None:
    draft = RiskCheckDraft(
        summary="右膝疼痛时深蹲风险较高。",
        level="high",
        reasons=[RiskReasonDraft(text="膝部 active 伤病")],
        alternatives=[AlternativeExercise(name="坐姿腿屈伸", reason="减少屈膝负重")],
        see_doctor=True,
    )
    output = await RiskCheckAgent(FakeLLM(draft)).run(state("右膝疼能做深蹲吗"))

    assert output.structured is not None
    assert output.structured["level"] == "high"
    assert output.structured["sources"] == []
    assert "rule_id" not in output.structured["reasons"][0]
    assert "风险等级：高" in output.content
    assert "坐姿腿屈伸" in output.content
    assert "就医" in output.content


def test_risk_source_requires_real_identifiers() -> None:
    with pytest.raises(ValidationError):
        RiskSource(kind="rule")
    with pytest.raises(ValidationError):
        RiskSource(kind="knowledge", doc_id="doc-1")