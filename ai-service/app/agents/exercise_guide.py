from __future__ import annotations

from typing import Any

from app.agents.common import AgentOutput, build_agent_messages, bullet_lines, invoke_structured
from app.schemas.exercise_guide import ExerciseGuideDraft


class ExerciseGuideAgent:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(ExerciseGuideDraft, method="function_calling")

    async def run(self, state: dict[str, Any]) -> AgentOutput:
        draft = await invoke_structured(
            self._chain,
            ExerciseGuideDraft,
            build_agent_messages("exercise_guide", state),
        )
        structured = draft.model_dump(
            mode="json",
            exclude={"overview"},
            exclude_none=True,
        )
        structured["source_chunk_ids"] = []
        structured.pop("equipment_id", None)
        return AgentOutput(content=_compose_content(draft), structured=structured)


def _compose_content(draft: ExerciseGuideDraft) -> str:
    lines = [draft.overview.strip(), ""]
    lines.extend(bullet_lines("准备", draft.preparation_steps))
    lines.extend(bullet_lines("步骤", draft.action_steps))
    if draft.breathing.strip():
        lines.append(f"呼吸：{draft.breathing.strip()}")
    lines.extend(bullet_lines("常见错误", draft.common_mistakes))
    lines.extend(bullet_lines("注意", draft.cautions))
    return "\n".join(line for line in lines if line is not None).strip()