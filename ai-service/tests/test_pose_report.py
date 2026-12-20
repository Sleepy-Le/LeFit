from __future__ import annotations

import pytest
from pydantic import ValidationError

from app.agents.pose_report import PoseReportAgent
from app.errors import AppError
from app.schemas.pose import PoseCommentDraft, PoseCommentRequest


class FakeChain:
    def __init__(self) -> None:
        self.messages = None

    async def ainvoke(self, messages):
        self.messages = messages
        return PoseCommentDraft(
            summary="本次训练完成度较好。",
            main_issues=["膝内扣"],
            suggestions=["降低重量"],
            next_session_advice="下次保持两组热身。",
        )


class FakeLLM:
    def __init__(self) -> None:
        self.chain = FakeChain()

    def with_structured_output(self, schema, method):
        self.schema = schema
        self.method = method
        return self.chain


def request(action_points: list[dict] | None = None) -> PoseCommentRequest:
    return PoseCommentRequest(
        request_id="req-1",
        user_id=7,
        action_type="squat",
        view_angle="front",
        rule_version="squat-v1",
        stats={
            "action_type": "squat",
            "total_reps": 3,
            "quality_score": 86.5,
            "data_status": "complete",
        },
        profile={"experience_level": "beginner"},
        action_points=action_points or [],
    )


@pytest.mark.asyncio
async def test_pose_report_agent_includes_action_points() -> None:
    llm = FakeLLM()
    agent = PoseReportAgent(llm)
    draft = await agent.run(
        request(
            [
                {
                    "title": "深蹲",
                    "section_path": "动作要点",
                    "text": "膝盖与脚尖方向一致。",
                }
            ]
        )
    )
    assert draft.main_issues == ["膝内扣"]
    joined = "\n".join(str(message.content) for message in llm.chain.messages)
    assert "知识库动作要点" in joined
    assert "膝盖与脚尖方向一致" in joined


@pytest.mark.asyncio
async def test_pose_report_agent_marks_missing_action_points() -> None:
    llm = FakeLLM()
    agent = PoseReportAgent(llm)
    await agent.run(request())
    joined = "\n".join(str(message.content) for message in llm.chain.messages)
    assert "知识库中没有相关资料" in joined


def test_pose_comment_schema_limits_issues_and_suggestions() -> None:
    with pytest.raises(ValidationError):
        PoseCommentDraft(
            summary="总结",
            main_issues=["1", "2", "3"],
            suggestions=["1"],
            next_session_advice="下次继续",
        )
    with pytest.raises(ValidationError):
        PoseCommentDraft(
            summary="总结",
            main_issues=["1"],
            suggestions=["1", "2", "3"],
            next_session_advice="下次继续",
        )

class UnsafeChain(FakeChain):
    async def ainvoke(self, messages):
        self.messages = messages
        return PoseCommentDraft(
            summary="目前无伤病记录，可以正常训练。",
            main_issues=["膝内扣"],
            suggestions=["降低重量"],
            next_session_advice="下次继续。",
        )


class UnsafeLLM(FakeLLM):
    def __init__(self) -> None:
        self.chain = UnsafeChain()

    def with_structured_output(self, schema, method):
        self.schema = schema
        self.method = method
        return self.chain


@pytest.mark.asyncio
async def test_pose_report_rejects_no_injury_claim_when_unconfirmed() -> None:
    agent = PoseReportAgent(UnsafeLLM())
    payload = request()
    payload.profile = {"injury_status": "unconfirmed"}
    with pytest.raises(AppError) as exc:
        await agent.run(payload)
    assert getattr(exc.value, "error_key", "") == "AI_INVALID_OUTPUT"


@pytest.mark.asyncio
async def test_degraded_pose_never_reaches_model() -> None:
    llm = FakeLLM()
    payload = request()
    payload.stats["data_status"] = "degraded"
    with pytest.raises(AppError) as exc:
        await PoseReportAgent(llm).run(payload)
    assert exc.value.error_key == "AI_INVALID_OUTPUT"
    assert llm.chain.messages is None


@pytest.mark.asyncio
async def test_side_pushup_cannot_claim_flare() -> None:
    class Flare(FakeChain):
        async def ainvoke(self, messages):
            draft = await super().ainvoke(messages)
            draft.main_issues = ["肘部外展"]
            return draft

    llm = FakeLLM()
    llm.chain = Flare()
    payload = request()
    payload.action_type = "pushup"
    payload.view_angle = "side"
    payload.stats["action_type"] = "pushup"
    with pytest.raises(AppError) as exc:
        await PoseReportAgent(llm).run(payload)
    assert exc.value.error_key == "AI_INVALID_OUTPUT"
