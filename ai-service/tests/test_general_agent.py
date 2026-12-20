from __future__ import annotations

from app.agents.general import build_general_messages
from app.schemas.chat import ChatStreamRequest, HistoryMessage


def test_build_general_messages_orders_history_and_question() -> None:
    request = ChatStreamRequest(
        request_id="req",
        user_id=1,
        session_id=2,
        thread_id="thread",
        user_message_id="user-1",
        assistant_message_id="assistant-1",
        question="第二个问题",
        history_summary="用户想减脂。",
        history=[
            HistoryMessage(message_id="h1", role="user", content="第一个问题"),
            HistoryMessage(message_id="h2", role="assistant", content="第一个回答"),
        ],
    )

    messages = build_general_messages(request)

    assert messages[0].type == "system"
    assert "LeFit" in messages[0].content
    assert messages[1].content == "此前对话摘要：用户想减脂。"
    assert messages[2].content == "第一个问题"
    assert messages[3].content == "第一个回答"
    assert messages[4].content == "第二个问题"


def test_build_general_messages_includes_profile_snapshot() -> None:
    request = ChatStreamRequest(
        request_id="req",
        user_id=1,
        session_id=2,
        thread_id="thread",
        user_message_id="user-1",
        assistant_message_id="assistant-1",
        question="今天练什么",
    )

    messages = build_general_messages(
        request,
        {"experience_level": "beginner", "goal": "fat_loss"},
    )

    assert any("用户档案快照" in str(message.content) for message in messages)
    assert any("fat_loss" in str(message.content) for message in messages)

def test_build_general_messages_includes_retrieval_context() -> None:
    from app.retrieval.search import RetrievedChunk

    request = ChatStreamRequest(
        request_id="req",
        user_id=1,
        session_id=2,
        thread_id="thread",
        user_message_id="user-1",
        assistant_message_id="assistant-1",
        question="深蹲膝盖内扣怎么办",
    )
    item = RetrievedChunk(
        chunk_id="doc-1:1:2",
        doc_id="doc-1",
        doc_version=1,
        title="深蹲指南",
        section_path="深蹲指南 / 常见错误",
        source_name="squat.md",
        text="膝盖内扣是常见错误，应保持膝盖与脚尖方向一致。",
        score=0.03,
        dense_score=0.67,
        text_score=1.36,
    )

    messages = build_general_messages(request, retrieval_items=[item])

    context = str(messages[1].content)
    assert "知识库检索结果" in context
    assert "深蹲指南" in context
    assert "膝盖内扣" in context
    assert "chunk_id" in context


def test_build_general_messages_marks_empty_retrieval() -> None:
    request = ChatStreamRequest(
        request_id="req",
        user_id=1,
        session_id=2,
        thread_id="thread",
        user_message_id="user-1",
        assistant_message_id="assistant-1",
        question="深蹲膝盖内扣怎么办",
    )

    messages = build_general_messages(request, retrieval_items=[])

    assert "知识库检索没有返回相关资料" in str(messages[1].content)
