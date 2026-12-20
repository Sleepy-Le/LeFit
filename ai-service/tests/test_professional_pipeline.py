from __future__ import annotations

import pytest

from app.agents.common import AgentOutput
from app.agents.pipeline import build_professional_graph, requirement_question
from app.errors import AI_RETRIEVAL_FAILED, AppError
from app.retrieval.search import RetrievedChunk, SearchOutcome
from app.rules import load_default_rules


class FakeAgent:
    def __init__(self, output: AgentOutput | None = None) -> None:
        self.calls = 0
        self.state = None
        self.output = output or AgentOutput(content="已生成", structured={"kind": "test"})

    async def run(self, state):
        self.calls += 1
        self.state = state
        return self.output


def profile(**overrides) -> dict:
    value = {
        "profile_completed": True,
        "experience_level": "beginner",
        "goal": "fat_loss",
        "weekly_training_days": 3,
        "session_duration_min": 45,
        "injury_status": "none",
        "active_conditions": [],
    }
    value.update(overrides)
    return value


def make_graph():
    agents = {
        "training_plan": FakeAgent(),
        "exercise_guide": FakeAgent(),
        "risk_check": FakeAgent(),
    }
    return build_professional_graph(agents), agents


def run_state(intent: str, snapshot: dict | None) -> dict:
    return {
        "question": "给我安排训练",
        "intent": intent,
        "profile": snapshot,
        "history": [],
        "history_summary": None,
    }


def test_training_plan_missing_profile_returns_clarification() -> None:
    question = requirement_question("training_plan", None)
    assert question is not None
    assert "训练档案" in question


def test_training_plan_unconfirmed_injury_returns_clarification() -> None:
    question = requirement_question(
        "training_plan", profile(injury_status="unconfirmed")
    )
    assert question is not None
    assert "伤病" in question


def test_risk_check_without_active_condition_returns_clarification() -> None:
    question = requirement_question(
        "risk_check", profile(injury_status="none", active_conditions=[])
    )
    assert question is not None
    assert "伤病" in question


def test_exercise_guide_has_no_profile_precondition() -> None:
    assert requirement_question("exercise_guide", None) is None


@pytest.mark.asyncio
async def test_graph_routes_to_training_plan_agent() -> None:
    graph, agents = make_graph()

    result = await graph.ainvoke(run_state("training_plan", profile()))

    assert agents["training_plan"].calls == 1
    assert agents["exercise_guide"].calls == 0
    assert result["outcome"]["content"] == "已生成"
    assert result["outcome"]["structured"] == {
        "kind": "test",
        "source_chunk_ids": [],
    }


@pytest.mark.asyncio
async def test_graph_returns_clarification_without_calling_agent() -> None:
    graph, agents = make_graph()

    result = await graph.ainvoke(run_state("training_plan", None))

    assert agents["training_plan"].calls == 0
    assert result["outcome"]["needs_clarification"] is True
    assert result["outcome"]["structured"] is None


@pytest.mark.asyncio
async def test_graph_routes_exercise_guide_without_profile() -> None:
    graph, agents = make_graph()

    result = await graph.ainvoke(run_state("exercise_guide", None))

    assert agents["exercise_guide"].calls == 1
    assert result["outcome"]["needs_clarification"] is False


@pytest.mark.asyncio
async def test_graph_routes_risk_check_with_active_condition() -> None:
    graph, agents = make_graph()
    snapshot = profile(
        injury_status="has_conditions",
        active_conditions=[{"body_part": "膝", "description": "疼痛"}],
    )

    result = await graph.ainvoke(run_state("risk_check", snapshot))

    assert agents["risk_check"].calls == 1
    assert result["outcome"]["content"] == "已生成"


class FakeTools:
    def __init__(self, items: list[RetrievedChunk], fail: bool = False) -> None:
        self.items = items
        self.fail = fail
        self.knowledge_calls = 0
        self.detail_calls = 0
        self.training_summary_calls = 0

    async def search_knowledge(self, query: str, request_id: str):
        self.knowledge_calls += 1
        if self.fail:
            raise AI_RETRIEVAL_FAILED
        return SearchOutcome(items=self.items, knowledge_version=1)

    async def get_recent_sessions(self, user_id: int, request_id: str):
        self.detail_calls += 1
        self.training_summary_calls += 1
        return {"available": False, "reason": "NO_TRAINING_RECORDS"}

    async def search_published_equipment(self, query: str, request_id: str):
        self.detail_calls += 1
        return []

    async def search_published_exercises(self, query: str, request_id: str):
        self.detail_calls += 1
        return [{"id": 42, "name": "深蹲", "bodyweight": True}]

    async def get_published_equipment(self, equipment_id: int, request_id: str):
        self.detail_calls += 1
        return None


def retrieved_item(chunk_id: str = "doc-plan:1:1") -> RetrievedChunk:
    return RetrievedChunk(
        chunk_id=chunk_id,
        doc_id="doc-plan",
        doc_version=1,
        title="训练计划原则",
        section_path="训练计划原则 / 频率",
        source_name="planning.md",
        text="新手每周训练 3 天，先安排全身基础动作。",
        score=0.03,
        dense_score=0.7,
        text_score=1.1,
    )


@pytest.mark.asyncio
async def test_graph_retrieves_before_agent_and_returns_real_sources() -> None:
    graph, agents = make_graph()
    tools = FakeTools([retrieved_item()])
    state = run_state("training_plan", profile())
    state["tools"] = tools
    state["user_id"] = 1
    state["request_id"] = "req-1"

    result = await graph.ainvoke(state)

    assert tools.knowledge_calls == 1
    assert tools.training_summary_calls == 1
    assert agents["training_plan"].state["retrieval_items"][0].chunk_id == "doc-plan:1:1"
    assert agents["training_plan"].state["training_summary"]["available"] is False
    assert result["sources"][0]["source_id"] == "doc-plan:1:1"
    assert result["outcome"]["structured"]["source_chunk_ids"] == ["doc-plan:1:1"]


@pytest.mark.asyncio
async def test_graph_marks_no_knowledge_result_without_inventing_sources() -> None:
    graph, agents = make_graph()
    tools = FakeTools([])
    state = run_state("exercise_guide", None)
    state["tools"] = tools
    state["user_id"] = 1
    state["request_id"] = "req-1"

    result = await graph.ainvoke(state)

    assert tools.knowledge_calls == 1
    assert result["sources"] == []
    assert agents["exercise_guide"].state["equipment_context"]["exercises"][0]["id"] == 42
    assert result["outcome"]["content"].startswith("知识库中没有相关资料。")
    assert result["outcome"]["structured"]["source_chunk_ids"] == []


@pytest.mark.asyncio
async def test_graph_propagates_retrieval_failure() -> None:
    graph, _ = make_graph()
    tools = FakeTools([], fail=True)
    state = run_state("training_plan", profile())
    state["tools"] = tools
    state["user_id"] = 1
    state["request_id"] = "req-1"

    with pytest.raises(AppError) as exc_info:
        await graph.ainvoke(state)
    assert exc_info.value.error_key == AI_RETRIEVAL_FAILED.error_key


def knee_profile() -> dict:
    return profile(
        injury_status="has_conditions",
        active_conditions=[
            {
                "body_part": "膝",
                "description": "右膝疼痛",
                "restricted_movements": ["深蹲"],
                "doctor_advice_summary": "避免深屈膝负重",
            }
        ],
    )


@pytest.mark.asyncio
async def test_graph_applies_plan_rules_after_generation() -> None:
    plan = {
        "schema_version": "1.0",
        "cycle_weeks": 4,
        "split_type": "上下肢",
        "days": [
            {
                "day_index": 1,
                "focus": "下肢",
                "exercises": [
                    {
                        "name": "杠铃深蹲",
                        "sets": 3,
                        "reps": "8-12",
                        "rpe": 7,
                        "rest_seconds": 90,
                    }
                ],
            }
        ],
        "progression": "每周增加 1 组",
        "cautions": [],
        "source_chunk_ids": [],
    }
    agents = {
        "training_plan": FakeAgent(AgentOutput(content="计划", structured=plan)),
        "exercise_guide": FakeAgent(),
        "risk_check": FakeAgent(),
    }
    graph = build_professional_graph(agents, rules=load_default_rules())

    result = await graph.ainvoke(run_state("training_plan", knee_profile()))

    structured = result["outcome"]["structured"]
    exercise = structured["days"][0]["exercises"][0]
    assert exercise["name"] == "坐姿腿屈伸"
    assert exercise["replaced_from"] == "杠铃深蹲"
    assert "replacement_reason" in exercise
    assert structured["rule_version"] == "contra-v1"


@pytest.mark.asyncio
async def test_graph_keeps_rule_risk_level_above_model_level() -> None:
    risk_output = {
        "schema_version": "1.0",
        "level": "low",
        "reasons": [{"text": "模型认为风险低"}],
        "sources": [],
        "alternatives": [],
        "see_doctor": False,
        "source_chunk_ids": [],
    }
    agents = {
        "training_plan": FakeAgent(),
        "exercise_guide": FakeAgent(),
        "risk_check": FakeAgent(AgentOutput(content="风险低", structured=risk_output)),
    }
    graph = build_professional_graph(agents, rules=load_default_rules())

    result = await graph.ainvoke(run_state("risk_check", knee_profile()))

    structured = result["outcome"]["structured"]
    assert structured["level"] == "high"
    assert structured["see_doctor"] is True
    assert structured["rule_version"] == "contra-v1"
    assert any(item["kind"] == "rule" for item in structured["sources"])
    assert any("rule_id" in item for item in structured["reasons"])