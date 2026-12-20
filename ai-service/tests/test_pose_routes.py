from __future__ import annotations

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.privacy import authorize
from app.schemas.intent import IntentDecision
from app.schemas.pose import PoseCommentDraft


class FakeClassifier:
    async def __call__(self, messages):
        return IntentDecision(intent="general")


class FakeGoClient:
    async def get_ai_context(self, user_id: int, request_id: str):
        return None

    async def aclose(self) -> None:
        pass


class FakePoseAgent:
    def __init__(self) -> None:
        self.last = None

    async def run(self, payload):
        self.last = payload
        return PoseCommentDraft(
            summary="本次深蹲整体稳定。",
            main_issues=["第 2 组出现膝内扣"],
            suggestions=["降低重量并放慢下蹲速度"],
            next_session_advice="下次先做 2 组徒手深蹲热身。",
        )


def make_app() -> tuple[TestClient, FakePoseAgent]:
    settings = Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-embedding-key",
        checkpointer_backend="memory",
    )
    agent = FakePoseAgent()
    app = create_app(
        settings,
        classifier=FakeClassifier(),
        go_client=FakeGoClient(),
        pose_report_agent=agent,
    )
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    return TestClient(app), agent


def payload() -> dict:
    return {
        "request_id": "req-pose-1",
        "user_id": 7,
        "action_type": "squat",
        "view_angle": "front",
        "rule_version": "squat-v1",
        "stats": {
            "action_type": "squat",
            "total_reps": 3,
            "quality_score": 86.5,
            "data_status": "complete",
        },
        "profile": {"experience_level": "beginner", "goal": "fat_loss"},
        "action_points": [
            {
                "title": "深蹲",
                "section_path": "动作要点",
                "text": "膝盖与脚尖方向一致。",
            }
        ],
    }


def test_pose_comment_returns_structured_comment() -> None:
    client, agent = make_app()
    response = client.post(
        "/internal/v1/pose/comment",
        json=payload(),
        headers={"X-Internal-Key": "x" * 32},
    )
    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert body["data"]["model"] == "test-model"
    assert body["data"]["comment"]["main_issues"] == ["第 2 组出现膝内扣"]
    assert agent.last is not None


def test_pose_comment_requires_internal_key() -> None:
    client, _ = make_app()
    response = client.post("/internal/v1/pose/comment", json=payload())
    assert response.status_code == 403