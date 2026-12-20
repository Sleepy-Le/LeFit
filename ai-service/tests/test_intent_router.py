from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.agents.router import build_intent_graph, build_intent_messages, route_decision
from app.schemas.intent import IntentDecision


class FakeClassifier:
    def __init__(self, decision: IntentDecision) -> None:
        self.decision = decision
        self.messages = None

    async def __call__(self, messages):
        self.messages = messages
        return self.decision


def test_intent_decision_requires_question_when_clarifying() -> None:
    with pytest.raises(ValidationError):
        IntentDecision(intent="general", needs_clarification=True)


def test_intent_decision_clears_question_when_not_clarifying() -> None:
    decision = IntentDecision(
        intent="general",
        needs_clarification=False,
        clarification_question="不应保留",
    )
    assert decision.clarification_question is None


@pytest.mark.parametrize(
    ("intent", "expected"),
    [
        ("general", "general"),
        ("training_plan", "training_plan"),
        ("nutrition", "nutrition"),
        ("exercise_guide", "exercise_guide"),
        ("risk_check", "risk_check"),
    ],
)
def test_route_decision_by_intent(intent: str, expected: str) -> None:
    decision = IntentDecision(intent=intent)
    assert route_decision({"decision": decision.model_dump()}) == expected


def test_route_decision_clarification_wins() -> None:
    decision = IntentDecision(
        intent="nutrition",
        needs_clarification=True,
        clarification_question="这是食物图片吗？",
    )
    assert route_decision({"decision": decision.model_dump()}) == "clarify"


@pytest.mark.asyncio
async def test_intent_graph_returns_decision_and_route() -> None:
    classifier = FakeClassifier(IntentDecision(intent="general", reason="常识问题"))
    graph = build_intent_graph(classifier)

    result = await graph.ainvoke(
        {"question": "睡眠不好怎么恢复？", "profile": None},
        config={"configurable": {"history": []}},
    )

    assert result["decision"]["intent"] == "general"
    assert result["route"] == "general"
    assert classifier.messages is not None


def test_build_intent_messages_limits_history_to_recent_messages() -> None:
    history = [
        {"role": "user" if index % 2 == 0 else "assistant", "content": f"历史{index}"}
        for index in range(8)
    ]

    messages = build_intent_messages("当前问题", None, history, None)
    joined = "\n".join(str(message.content) for message in messages)

    assert "历史0" not in joined
    assert "历史3" not in joined
    assert "历史4" in joined
    assert "历史7" in joined
    assert "历史仅用于理解指代" in joined


def test_build_intent_messages_includes_profile_and_history() -> None:
    messages = build_intent_messages(
        "今天练什么",
        "用户想减脂",
        [
            {"role": "user", "content": "我想减脂"},
            {"role": "assistant", "content": "先说说你的器械"},
        ],
        {"experience_level": "beginner", "goal": "fat_loss"},
    )

    joined = "\n".join(str(message.content) for message in messages)
    assert "用户档案快照" in joined
    assert "experience_level" in joined
    assert "此前对话摘要" in joined
    assert "我想减脂" in joined
    assert "先说说你的器械" in joined
    assert messages[-1].content == "今天练什么"