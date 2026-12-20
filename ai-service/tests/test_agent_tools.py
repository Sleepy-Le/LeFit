from __future__ import annotations

import pytest

from app.agents.tools import ToolExecutor, ToolLimitError
from app.retrieval.search import SearchOutcome


class FakeRetriever:
    def __init__(self) -> None:
        self.calls = 0

    async def search(self, query: str, request_id: str = "", top_k: int | None = None):
        self.calls += 1
        return SearchOutcome(items=[], knowledge_version=1)


class FakeGoClient:
    def __init__(self) -> None:
        self.equipment_queries: list[str] = []
        self.equipment_ids: list[int] = []
        self.summary_calls = 0

    async def search_published_equipment(self, query: str, limit: int, request_id: str):
        self.equipment_queries.append(query)
        return [{"id": 1, "name": "哑铃"}]

    async def get_published_equipment(self, equipment_id: int, request_id: str):
        self.equipment_ids.append(equipment_id)
        return {"id": equipment_id, "name": "深蹲架"}

    async def get_training_summary(self, user_id: int, request_id: str):
        self.summary_calls += 1
        return {"available": False, "reason": "NO_TRAINING_RECORDS"}

    async def get_ai_context(self, user_id: int, request_id: str):
        return {"user_id": user_id}


@pytest.mark.asyncio
async def test_knowledge_search_is_not_a_detail_tool_call() -> None:
    retriever = FakeRetriever()
    tools = ToolExecutor(retriever, FakeGoClient())

    await tools.search_knowledge("深蹲怎么做", "req-1")
    await tools.search_knowledge("深蹲常见错误", "req-1")

    assert retriever.calls == 2
    assert tools.detail_calls == 0
    assert tools.steps == 2


@pytest.mark.asyncio
async def test_detail_tools_are_limited_to_two_calls() -> None:
    go_client = FakeGoClient()
    tools = ToolExecutor(FakeRetriever(), go_client)

    await tools.search_published_equipment("哑铃", "req-1")
    await tools.get_recent_sessions(1, "req-1")
    with pytest.raises(ToolLimitError):
        await tools.get_published_equipment(2, "req-1")

    assert tools.detail_calls == 3
    assert go_client.equipment_ids == []


@pytest.mark.asyncio
async def test_tool_loop_is_limited_to_four_steps() -> None:
    tools = ToolExecutor(FakeRetriever(), FakeGoClient())

    await tools.search_knowledge("a", "req-1")
    await tools.search_knowledge("b", "req-1")
    await tools.search_knowledge("c", "req-1")
    await tools.search_knowledge("d", "req-1")
    with pytest.raises(ToolLimitError):
        await tools.search_knowledge("e", "req-1")