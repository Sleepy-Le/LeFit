from __future__ import annotations

from typing import Any

from app.agents.common import AgentOutput, build_agent_messages, invoke_structured
from app.schemas.plan import TrainingPlanDraft


class TrainingPlanAgent:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(TrainingPlanDraft, method="function_calling")

    async def run(self, state: dict[str, Any]) -> AgentOutput:
        draft = await invoke_structured(
            self._chain,
            TrainingPlanDraft,
            build_agent_messages("training_plan", state),
        )
        structured = draft.model_dump(
            mode="json",
            exclude={"explanation"},
            exclude_none=True,
        )
        # Go resolves IDs from the current published catalog after rule replacements.
        for day in structured["days"]:
            for exercise in day["exercises"]:
                exercise.pop("exercise_id", None)
        structured["source_chunk_ids"] = []
        structured.pop("rule_version", None)
        return AgentOutput(content=draft.explanation.strip(), structured=structured)