from __future__ import annotations

from typing import Any

from app.agents.common import AgentOutput, build_agent_messages, bullet_lines, invoke_structured
from app.schemas.risk_check import RiskCheckDraft

LEVEL_LABELS = {
    "low": "低",
    "medium": "中",
    "high": "高",
    "contraindicated": "禁忌",
}


class RiskCheckAgent:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(RiskCheckDraft, method="function_calling")

    async def run(self, state: dict[str, Any]) -> AgentOutput:
        draft = await invoke_structured(
            self._chain,
            RiskCheckDraft,
            build_agent_messages("risk_check", state),
        )
        structured = draft.model_dump(
            mode="json",
            exclude={"summary"},
            exclude_none=True,
        )
        structured["sources"] = []
        structured.pop("rule_version", None)
        for reason in structured.get("reasons", []):
            reason.pop("rule_id", None)
            reason.pop("chunk_id", None)
        return AgentOutput(content=_compose_content(draft), structured=structured)


def _compose_content(draft: RiskCheckDraft) -> str:
    lines = [f"风险等级：{LEVEL_LABELS[draft.level]}", draft.summary.strip()]
    lines.extend(bullet_lines("原因", [reason.text for reason in draft.reasons]))
    if draft.alternatives:
        lines.append("可替代动作：")
        lines.extend(
            f"- {item.name}：{item.reason.strip()}" for item in draft.alternatives
        )
    if draft.see_doctor:
        lines.append("建议停止相关动作并就医，由医生评估后再决定训练安排。")
    else:
        lines.append("如出现疼痛加重、关节肿胀或活动受限，请停止训练并就医。")
    return "\n".join(line for line in lines if line).strip()