from __future__ import annotations

import base64
import json

import pytest
from fastapi.testclient import TestClient
from pydantic import ValidationError

from app.config import Settings
from app.errors import AI_RETRIEVAL_FAILED, AI_UPSTREAM_ERROR
from app.main import create_app
from app.privacy import authorize
from app.retrieval.search import RetrievedChunk, SearchOutcome
from app.schemas.intent import IntentDecision


def make_settings(**overrides) -> Settings:
    values = {
        "internal_secret": "x" * 32,
        "model_api_key": "test-key",
        "model_base_url": "http://127.0.0.1:9/v1",
        "text_model": "test-model",
        "embedding_api_key": "test-embedding-key",
        "checkpointer_backend": "memory",
    }
    values.update(overrides)
    return Settings(_env_file=None, **values)


class FakeIntentClassifier:
    def __init__(self, decision: IntentDecision | None = None) -> None:
        self.decision = decision or IntentDecision(intent="general")
        self.calls = 0

    async def __call__(self, messages):
        self.calls += 1
        return self.decision


PNG_1PX = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/p9sAAAAASUVORK5CYII="
)


class FakeGoClient:
    def __init__(self, profile: dict | None = None) -> None:
        self.profile = profile
        self.image_requests: list[int] = []

    async def get_image_file(self, file_id: int, request_id: str) -> bytes:
        self.image_requests.append(file_id)
        return PNG_1PX

    async def get_chat_facts(self, uid, rid, params):
        return {**params, "today":params["to"],
            "training":{"sessions":0,"days":0,"effective_sets":0},
            "food":{"days":0,"complete_days":0,"kcal_min":None,"kcal_max":None},
            "plan":{"pending":False,"active":False,"minutes":None,"equipment_confirmed":False,
                    "paused":False,"state":"insufficient"}}

    async def get_ai_context(self, user_id: int, request_id: str) -> dict | None:
        return self.profile

    async def get_knowledge_state(self, request_id: str) -> dict:
        return {"version": 0, "documents": []}

    async def get_training_summary(self, user_id: int, request_id: str) -> dict:
        return {
            "window_days": 28,
            "actual_training": {"available": False, "reason": "NO_TRAINING_RECORDS"},
            "adopted_plans": {"available": False, "reason": "PLAN_FEATURE_NOT_AVAILABLE"},
        }

    async def search_published_equipment(
        self, query: str, limit: int, request_id: str
    ) -> list[dict]:
        return []

    async def get_published_equipment(self, equipment_id: int, request_id: str) -> dict | None:
        return None

    async def aclose(self) -> None:
        pass


def make_app(
    decision: IntentDecision | None = None,
    go_client: FakeGoClient | None = None,
    knowledge_retriever=None,
    professional_graph=None,
    vision_client=None,
) -> tuple:
    classifier = FakeIntentClassifier(decision)
    app = create_app(
        make_settings(),
        classifier=classifier,
        go_client=go_client or FakeGoClient(),
        knowledge_retriever=knowledge_retriever,
        professional_graph=professional_graph,
        vision_client=vision_client,
    )
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    return app, classifier


class FakeLLM:
    def __init__(
        self,
        chunks: list[str],
        error: Exception | None = None,
        completion: str = "生成的标题",
    ) -> None:
        self.chunks = chunks
        self.error = error
        self.completion = completion
        self.messages = None
        self.completion_messages = None
        self.usage: dict[str, int | None] | None = None
        self.closed = False
        self.stream_closed = False

    async def astream(self, messages, usage_out=None):
        self.messages = messages
        if usage_out is not None and self.usage:
            usage_out.update(self.usage)
        try:
            if self.error is not None:
                raise self.error
            for chunk in self.chunks:
                yield chunk
        finally:
            self.stream_closed = True

    async def acomplete(self, messages) -> str:
        self.completion_messages = messages
        return self.completion

    async def aclose(self) -> None:
        self.closed = True


def parse_events(body: str) -> list[tuple[str, dict]]:
    events: list[tuple[str, dict]] = []
    for block in body.strip().split("\n\n"):
        if not block.strip() or block.startswith(":"):
            continue
        name = ""
        data_lines: list[str] = []
        for line in block.splitlines():
            if line.startswith("event:"):
                name = line.removeprefix("event:").strip()
            elif line.startswith("data:"):
                data_lines.append(line.removeprefix("data:").strip())
        assert name, block
        assert len(data_lines) == 1, block
        events.append((name, json.loads(data_lines[0])))
    return events


class FakeVision:
    def __init__(self, result) -> None:
        self.result = result
        self.calls = 0

    async def recognize(self, data, mime_type, question, request_id):
        self.calls += 1
        assert data
        return self.result

    async def aclose(self) -> None:
        pass


def payload(**overrides) -> dict:
    values = {
        "request_id": "req-1",
        "user_id": 1,
        "session_id": 2,
        "thread_id": "thread-1",
        "user_message_id": "user-message-1",
        "assistant_message_id": "assistant-message-1",
        "question": "今天适合练什么？",
        "history": [],
    }
    values.update(overrides)
    return values


def test_personal_routing_and_no_shared_cache():
    from datetime import date, timedelta

    app, classifier = make_app()
    calls = []

    async def daily(uid, rid, end):
        calls.append(("facts", uid))
        return {
            "recent": {
                "from": str(date.fromisoformat(end) - timedelta(days=6)),
                "to": end,
                "sessions": 2,
                "effective_sets": 7,
                "training_days": 2,
            }
        }

    async def manifest(uid, rid, mode, refs):
        calls.append((mode, uid))
        return []

    app.state.go_client.get_daily_state = daily
    app.state.go_client.memory_items = manifest
    assert app.state.memory_tool.embeddings._cache is None
    with TestClient(app) as client:
        assert client.post("/internal/v1/memories/sync", json={}).status_code in (401, 403)
        for uid, q, answer in [
            (1, "上周训练几组", "7 个有效组"),
            (2, "最近总说没空的原因有哪些", "没有可核对"),
        ]:
            response = client.post(
                "/internal/v1/chat/stream",
                headers={"X-Internal-Key": "x" * 32},
                json=payload(question=q, user_id=uid),
            )
            events = parse_events(response.text)
            assert [k for k, _ in events] == ["meta", "delta", "result", "done"]
            assert answer in events[2][1]["content"]
    assert calls == [("facts", 1), ("manifest", 2)] and classifier.calls == 0


def test_settings_requires_model_key(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("DEEPSEEK_API_KEY", raising=False)
    monkeypatch.delenv("LEFIT_AI_MODEL_API_KEY", raising=False)
    with pytest.raises(ValidationError):
        Settings(_env_file=None, internal_secret="x" * 32)


def test_settings_requires_long_internal_secret() -> None:
    with pytest.raises(ValidationError):
        make_settings(internal_secret="short")


def test_stream_emits_meta_delta_result_done() -> None:
    app, _ = make_app()
    fake = FakeLLM(["先", "做热身。"])
    app.state.llm = fake

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-1"},
            json=payload(),
        )

    assert response.status_code == 200
    assert response.headers["content-type"].startswith("text/event-stream")
    assert response.headers["x-request-id"] == "req-1"
    events = parse_events(response.text)
    names = [name for name, _ in events]
    assert names == ["meta", "delta", "delta", "delta", "result", "done"]
    assert events[0][1] == {
        "message_id": "assistant-message-1",
        "session_id": 2,
        "selected_agent": "general",
        "request_id": "req-1",
    }
    assert events[1][1] == {"content": "知识库中没有相关资料。\n\n"}
    assert events[2][1] == {"content": "先"}
    assert events[4][1]["content"] == "知识库中没有相关资料。\n\n先做热身。"
    assert events[5][1]["message_id"] == "assistant-message-1"
    assert events[5][1]["finish_reason"] == "completed"
    assert events[5][1]["input_tokens"] is None
    assert events[5][1]["output_tokens"] is None
    assert events[5][1]["duration_ms"] >= 0
    assert fake.stream_closed is True


def test_stream_requires_internal_key() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM(["ok"])

    with TestClient(app) as client:
        response = client.post("/internal/v1/chat/stream", json=payload())

    assert response.status_code == 403
    body = response.json()
    assert body["code"] == 1008
    assert body["error_key"] == "AUTH_FORBIDDEN"
    assert body["request_id"]


def test_stream_rejects_invalid_payload() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM(["ok"])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(question=""),
        )

    assert response.status_code == 400
    body = response.json()
    assert body["code"] == 1001
    assert body["data"]["fields"][0]["field"] in {"question", "body"}


def test_stream_maps_model_error_to_error_event() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([], error=AI_UPSTREAM_ERROR)

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-err"},
            json=payload(),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "error"]
    error = events[1][1]
    assert error["code"] == 3003
    assert error["error_key"] == "AI_UPSTREAM_ERROR"
    assert error["request_id"] == "req-err"


def test_stream_rejects_empty_model_output_as_error() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "error"]
    assert events[1][1]["code"] == 3003


def test_nutrition_calls_professional_agent() -> None:
    class FakeNutritionGraph:
        async def ainvoke(self, state, *_args, **_kwargs):
            assert state["intent"] == "nutrition"
            return {
                "outcome": {
                    "content": "这份餐食大约 300 千卡。",
                    "structured": {"mode": "general", "items": []},
                    "needs_clarification": False,
                    "clarification_question": None,
                },
                "sources": [],
            }

    app, _ = make_app(
        IntentDecision(intent="nutrition"),
        professional_graph=FakeNutritionGraph(),
    )

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-nutrition"},
            json=payload(question="这份食物大概多少热量"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "delta", "result", "done"]
    assert events[0][1]["selected_agent"] == "nutrition"
    assert events[1][1]["content"] == "这份餐食大约 300 千卡。"
    assert events[2][1]["structured"]["mode"] == "general"
    assert events[0][1]["request_id"] == "req-nutrition"


def test_stream_done_includes_model_usage() -> None:
    app, _ = make_app()
    fake = FakeLLM(["回答"])
    fake.usage = {"input_tokens": 12, "output_tokens": 7}
    app.state.llm = fake

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(),
        )

    events = parse_events(response.text)
    done = events[-1][1]
    assert done["input_tokens"] == 12
    assert done["output_tokens"] == 7


def test_nutrition_clarification_returns_result_without_model() -> None:
    decision = IntentDecision(
        intent="nutrition",
        needs_clarification=True,
        clarification_question="这是食物图片吗？",
    )
    app, _ = make_app(decision)
    app.state.llm = FakeLLM(["不应该生成"])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(question="这能吃吗"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "result", "done"]
    assert events[1][1]["needs_clarification"] is True
    assert events[1][1]["clarification_question"] == "这是食物图片吗？"


class FakeProfessionalAgent:
    def __init__(self) -> None:
        self.calls = 0

    async def run(self, state):
        from app.agents.common import AgentOutput

        self.calls += 1
        return AgentOutput(
            content="这是一份训练计划。",
            structured={"schema_version": "1.0", "cycle_weeks": 4},
        )


def test_training_plan_stream_returns_structured_result() -> None:
    from app.agents.pipeline import build_professional_graph

    item = RetrievedChunk(
        chunk_id="doc-plan:1:1",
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
    agent = FakeProfessionalAgent()
    graph = build_professional_graph(
        {
            "training_plan": agent,
            "exercise_guide": FakeProfessionalAgent(),
            "risk_check": FakeProfessionalAgent(),
        }
    )
    app, _ = make_app(
        IntentDecision(intent="training_plan"),
        go_client=FakeGoClient(
            {
                "profile_completed": True,
                "experience_level": "beginner",
                "goal": "fat_loss",
                "weekly_training_days": 3,
                "session_duration_min": 45,
                "injury_status": "none",
                "active_conditions": [],
            }
        ),
        knowledge_retriever=FakeRetriever([item]),
        professional_graph=graph,
    )
    app.state.llm = FakeLLM(["不应该走 general"])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-prof"},
            json=payload(question="给我一份一周训练计划"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "sources", "delta", "result", "done"]
    assert events[0][1]["selected_agent"] == "training_plan"
    assert events[1][1]["items"][0]["source_id"] == "doc-plan:1:1"
    assert events[2][1] == {"content": "这是一份训练计划。"}
    result = events[3][1]
    assert result["intent"] == "training_plan"
    assert result["needs_clarification"] is False
    assert result["structured"] == {
        "schema_version": "1.0",
        "cycle_weeks": 4,
        "source_chunk_ids": ["doc-plan:1:1"],
    }
    assert result["plan_id"] is None
    assert agent.calls == 1


def test_training_plan_stream_clarifies_before_agent_when_profile_missing() -> None:
    from app.agents.pipeline import build_professional_graph

    agent = FakeProfessionalAgent()
    graph = build_professional_graph(
        {
            "training_plan": agent,
            "exercise_guide": FakeProfessionalAgent(),
            "risk_check": FakeProfessionalAgent(),
        }
    )
    app, _ = make_app(
        IntentDecision(intent="training_plan"),
        professional_graph=graph,
    )
    app.state.llm = FakeLLM(["不应该走 general"])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(question="给我一份一周训练计划"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "result", "done"]
    result = events[1][1]
    assert result["needs_clarification"] is True
    assert "训练档案" in result["clarification_question"]
    assert result["structured"] is None
    assert agent.calls == 0


def test_professional_retrieval_failure_returns_3008() -> None:
    from app.agents.pipeline import build_professional_graph

    graph = build_professional_graph(
        {
            "training_plan": FakeProfessionalAgent(),
            "exercise_guide": FakeProfessionalAgent(),
            "risk_check": FakeProfessionalAgent(),
        }
    )
    app, _ = make_app(
        IntentDecision(intent="training_plan"),
        go_client=FakeGoClient(
            {
                "profile_completed": True,
                "experience_level": "beginner",
                "goal": "fat_loss",
                "weekly_training_days": 3,
                "session_duration_min": 45,
                "injury_status": "none",
                "active_conditions": [],
            }
        ),
        knowledge_retriever=FailingRetriever(),
        professional_graph=graph,
    )

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-retrieval-fail"},
            json=payload(question="给我一份一周训练计划"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "error"]
    assert events[1][1]["code"] == 3008
    assert events[1][1]["error_key"] == "AI_RETRIEVAL_FAILED"
    assert events[1][1]["request_id"] == "req-retrieval-fail"


class RecordingNutritionGraph:
    def __init__(self) -> None:
        self.states = []

    async def ainvoke(self, state, *_args, **_kwargs):
        self.states.append(state)
        return {
            "outcome": {
                "content": "识别完成。",
                "structured": {"mode": "food_analysis", "items": []},
                "needs_clarification": False,
                "clarification_question": None,
            },
            "sources": [],
        }


def test_nutrition_enters_professional_graph() -> None:
    graph = RecordingNutritionGraph()
    app, _ = make_app(
        IntentDecision(intent="nutrition"),
        professional_graph=graph,
    )

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-nutrition"},
            json=payload(question="这份食物图片大概多少热量"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "delta", "result", "done"]
    assert app is not None
    assert graph.states and graph.states[0]["intent"] == "nutrition"


def test_clarification_returns_result_without_calling_model() -> None:
    decision = IntentDecision(
        intent="general",
        needs_clarification=True,
        clarification_question="你的训练目标是什么？",
    )
    app, _ = make_app(decision)
    app.state.llm = FakeLLM(["不应该生成"])

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(question="今天练什么"),
        )

    events = parse_events(response.text)
    assert [name for name, _ in events] == ["meta", "result", "done"]
    result = events[1][1]
    assert result["needs_clarification"] is True
    assert result["clarification_question"] == "你的训练目标是什么？"
    assert result["content"] == "你的训练目标是什么？"


def test_chat_does_not_persist_new_checkpoints_and_cleanup_is_idempotent() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM(["回答"])
    config = {"configurable": {"thread_id": "thread-clean"}}

    with TestClient(app) as client:
        client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(thread_id="thread-clean"),
        )
        assert app.state.checkpointer.get_tuple(config) is None

        response = client.delete(
            "/internal/v1/threads/thread-clean",
            headers={"X-Internal-Key": "x" * 32},
        )
        assert response.status_code == 204
        assert app.state.checkpointer.get_tuple(config) is None


def test_thread_cleanup_requires_internal_key() -> None:
    app, _ = make_app()
    with TestClient(app) as client:
        response = client.delete("/internal/v1/threads/thread-clean")
    assert response.status_code == 403
    assert response.json()["error_key"] == "AUTH_FORBIDDEN"


def test_title_endpoint_returns_model_title() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([], completion="睡眠恢复建议")

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/title",
            headers={"X-Internal-Key": "x" * 32},
            json={
                "request_id": "req-title",
                "user_id": 1,
                "session_id": 2,
                "question": "睡眠不足怎么恢复？",
            },
        )

    assert response.status_code == 200
    assert response.json()["data"]["title"] == "睡眠恢复建议"


def test_title_endpoint_rejects_empty_output() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([], completion="   ")

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/title",
            headers={"X-Internal-Key": "x" * 32},
            json={
                "request_id": "req-title",
                "user_id": 1,
                "session_id": 2,
                "question": "睡眠不足怎么恢复？",
            },
        )

    assert response.status_code == 502
    assert response.json()["error_key"] == "AI_INVALID_OUTPUT"


def test_summary_endpoint_truncates_to_300_chars() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([], completion="摘" * 350)

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/summary",
            headers={"X-Internal-Key": "x" * 32},
            json={
                "request_id": "req-summary",
                "user_id": 1,
                "session_id": 2,
                "messages": [
                    {"role": "user", "content": "我想减脂"},
                    {"role": "assistant", "content": "先控制饮食"},
                ],
            },
        )

    assert response.status_code == 200
    assert len(response.json()["data"]["summary"]) == 300


def test_summary_endpoint_requires_messages() -> None:
    app, _ = make_app()
    app.state.llm = FakeLLM([], completion="摘要")

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/summary",
            headers={"X-Internal-Key": "x" * 32},
            json={
                "request_id": "req-summary",
                "user_id": 1,
                "session_id": 2,
                "messages": [],
            },
        )

    assert response.status_code == 400
    assert response.json()["code"] == 1001


class FakeRetriever:
    def __init__(self, items: list[RetrievedChunk]) -> None:
        self.items = items

    async def search(self, query: str, request_id: str = "", top_k: int | None = None):
        return SearchOutcome(items=self.items, knowledge_version=3)


class FailingRetriever:
    async def search(self, query: str, request_id: str = "", top_k: int | None = None):
        raise AI_RETRIEVAL_FAILED


def test_stream_emits_no_knowledge_notice_before_model_delta() -> None:
    app, _ = make_app(knowledge_retriever=FakeRetriever([]))
    fake = FakeLLM(["这是常识建议。"])
    app.state.llm = fake

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-empty"},
            json=payload(question="RPE 是什么意思？"),
        )

    events = parse_events(response.text)
    names = [name for name, _ in events]
    assert names == ["meta", "delta", "delta", "result", "done"]
    assert events[1][1]["content"] == "知识库中没有相关资料。\n\n"
    assert events[3][1]["content"].startswith("知识库中没有相关资料。")
    assert any("系统已在回答开头" in str(message.content) for message in fake.messages)


def test_stream_emits_sources_before_delta_and_injects_context() -> None:
    item = RetrievedChunk(
        chunk_id="doc-1:1:2",
        doc_id="doc-1",
        doc_version=1,
        title="深蹲指南",
        section_path="深蹲指南 / 常见错误",
        source_name="squat.md",
        text="膝盖内扣是常见错误，应保持膝盖与脚尖方向一致。",
        score=0.0325,
        dense_score=0.67,
        text_score=1.36,
    )
    app, _ = make_app(knowledge_retriever=FakeRetriever([item]))
    fake = FakeLLM(["按资料回答。"])
    app.state.llm = fake

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32, "X-Request-ID": "req-src"},
            json=payload(question="深蹲膝盖内扣怎么办？"),
        )

    events = parse_events(response.text)
    names = [name for name, _ in events]
    assert names == ["meta", "sources", "delta", "result", "done"]
    source = events[1][1]["items"][0]
    assert source["source_type"] == "knowledge"
    assert source["source_id"] == "doc-1:1:2"
    assert source["doc_id"] == "doc-1"
    assert source["section_path"] == "深蹲指南 / 常见错误"
    assert source["title"] == "深蹲指南"
    assert any("知识库检索结果" in str(message.content) for message in fake.messages)


def test_nutrition_image_is_recognized_before_agent() -> None:
    from app.schemas.nutrition import NutritionItem, NutritionRecognition

    graph = RecordingNutritionGraph()
    go_client = FakeGoClient()
    vision = FakeVision(
        NutritionRecognition(
            items=[
                NutritionItem(
                    item_key="0",
                    name="米饭",
                    category="food",
                    calories_min=170,
                    calories_max=200,
                )
            ]
        )
    )
    app, _ = make_app(
        IntentDecision(intent="nutrition"),
        go_client=go_client,
        professional_graph=graph,
        vision_client=vision,
    )

    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/chat/stream",
            headers={"X-Internal-Key": "x" * 32},
            json=payload(question="这碗饭多少热量", image_file_id=11),
        )

    assert response.status_code == 200
    assert vision.calls == 1
    assert go_client.image_requests == [11]
    assert graph.states
    state = graph.states[0]
    assert state["image_file_id"] == 11
    assert state["vision_result"]["items"][0]["name"] == "米饭"
    assert state["vision_result"]["total_calories_min"] == 170
