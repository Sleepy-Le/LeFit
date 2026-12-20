from fastapi.testclient import TestClient
from langchain_core.messages import HumanMessage, SystemMessage
from test_chat_stream import FakeLLM, make_app, parse_events, payload


def test_contextual_review():
    app, classifier = make_app()
    llm = app.state.llm = FakeLLM(["请核对机位。"])
    ref = {"kind": "pose", "id": 31, "date": "2026-12-07", "summary": "指定报告提示膝内扣"}

    with TestClient(app) as client:

        def send(resource, q="这份记录有哪些需要核对的地方？"):
            return client.post(
                "/internal/v1/chat/stream",
                headers={"X-Internal-Key": "x" * 32},
                json=payload(question=q, resource=resource),
            )

        for invalid in ({"kind": "other"}, {"id": 0}, {"key": "secret"}, {"id": True}):
            assert send(ref | invalid).status_code == 400
        result = parse_events(send(ref).text)[-2][1]
        assert "膝内扣" in result["content"]
        assert result["evidence"]["items"][0]["report_id"] == 31
        assert llm.messages is None
        events = parse_events(send(ref, "这次要注意什么？").text)
        assert events[-2][1]["content"] == "请核对机位。"
        assert not classifier.calls
        assert isinstance(llm.messages[-2], HumanMessage)
        assert "指定报告" in llm.messages[-2].content
        assert all(
            "指定报告" not in x.content for x in llm.messages if isinstance(x, SystemMessage)
        )
        assert parse_events(send(ref, "膝疼还能练吗").text)[0][1]["selected_agent"] == "risk_check"
