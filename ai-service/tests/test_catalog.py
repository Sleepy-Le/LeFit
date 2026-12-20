import httpx
import pytest
from pydantic import ValidationError

from app.agents.tools import ToolExecutor
from app.clients.go_internal import GoInternalClient
from app.config import Settings
from app.schemas.plan import TrainingExercise


def test_plan_identifiers_are_distinct_and_optional():
    fields = dict(name="未知动作", sets=2, reps="10", rpe=6, rest_seconds=30)
    assert TrainingExercise(**fields).exercise_id is None
    parsed = TrainingExercise(**fields, exercise_id=12, equipment_id=47)
    assert (parsed.exercise_id, parsed.equipment_id) == (12, 47)
    for invalid in (0, -1, True, "42", 1.5):
        with pytest.raises(ValidationError):
            TrainingExercise(**fields, exercise_id=invalid)


@pytest.mark.asyncio
async def test_equipment_filters_and_visibility():
    def handler(request: httpx.Request):
        assert request.headers["X-Internal-Key"] == "x" * 32
        assert request.headers["X-Request-ID"] == "test"
        assert request.url.path == "/internal/v1/equipment/published"
        assert dict(request.url.params) == {
            "query": "别名", "limit": "3", "page": "2", "category_id": "9", "muscle": "chest"
        }
        rows = [{"status": "published", "exercises": [{"id": 17}]}, {"status": "draft"}]
        return httpx.Response(200, json={"code": 0, "data": {"items": rows}})

    settings = Settings(
        _env_file=None, internal_secret="x" * 32, model_api_key="test",
        checkpointer_backend="memory"
    )
    client = GoInternalClient(settings, transport=httpx.MockTransport(handler))
    try:
        tools = ToolExecutor(None, client)
        rows = await tools.search_published_equipment(
            "别名", "test", muscle="chest", category_id=9, page=2
        )
        assert rows == [{"status": "published", "exercises": [{"id": 17}]}]
    finally:
        await client.aclose()
