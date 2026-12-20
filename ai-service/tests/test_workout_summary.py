import json

import pytest

from app.agents.common import build_agent_messages


@pytest.mark.parametrize("sessions,sets", [(None, None), (1, 3)])
def test_plan_prompt_keeps_actual_separate_from_adopted(sessions, sets):
    summary = {
        "window_days": 28,
        "actual_training": {
            "available": sessions is not None,
            "sessions": sessions,
            "total_sets": sets,
            "volume_kg": None,
        },
        "adopted_plans": {"count": 1, "planned_sets": 4},
    }
    messages = build_agent_messages("training_plan", {"training_summary": summary})
    text = next(m.content for m in messages if "近期训练摘要：" in m.content)
    assert "无记录请说明数据不足" in text
    assert json.loads(text.split("近期训练摘要：")[1]) == summary
