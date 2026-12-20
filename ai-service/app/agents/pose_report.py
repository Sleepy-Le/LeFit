from __future__ import annotations

import json
from typing import Any

from langchain_core.messages import HumanMessage, SystemMessage

from app.agents.common import invoke_structured
from app.errors import AI_INVALID_OUTPUT
from app.prompts import load_prompt
from app.schemas.pose import PoseCommentDraft, PoseCommentRequest


class PoseReportAgent:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(
            PoseCommentDraft,
            method="function_calling",
        )

    async def run(self, payload: PoseCommentRequest) -> PoseCommentDraft:
        if payload.stats.get("data_status") != "complete":
            raise AI_INVALID_OUTPUT
        side_pushup = payload.action_type == "pushup" and payload.view_angle == "side"
        messages = [
            SystemMessage(content=load_prompt("pose_comment")),
            SystemMessage(
                content="本次统计：" + json.dumps(_statistics(payload.stats), ensure_ascii=False)
            ),
            SystemMessage(
                content="用户档案快照："
                + json.dumps(
                    {"injury_status": payload.profile.get("injury_status")}, ensure_ascii=False
                )
            ),
        ]
        if side_pushup:
            messages.append(
                SystemMessage(content="侧面俯卧撑未测量肘部外展，不得对该指标作出判断。")
            )
        if payload.action_points:
            points = [
                {
                    "标题": point.title,
                    "章节": point.section_path,
                    "内容": point.text,
                }
                for point in payload.action_points
            ]
            messages.append(
                SystemMessage(content="知识库动作要点：" + json.dumps(points, ensure_ascii=False))
            )
        else:
            messages.append(
                SystemMessage(
                    content=(
                        "知识库没有返回动作要点。点评中必须明确说明"
                        "“知识库中没有相关资料”，不要编造资料结论。"
                    )
                )
            )
        messages.append(HumanMessage(content="请生成本次姿态训练点评。"))
        draft = await invoke_structured(
            self._chain,
            PoseCommentDraft,
            messages,
        )
        if side_pushup and any(
            word in draft.model_dump_json()
            for word in ("肘部外展", "肘外展", "肘部向外", "flare_elbow")
        ):
            raise AI_INVALID_OUTPUT
        _guard_injury_wording(payload, draft)
        return draft


UNCONFIRMED_FORBIDDEN = (
    "无伤病",
    "没有伤病",
    "无医生限制",
    "没有医生限制",
    "已确认无伤病",
)


def _guard_injury_wording(payload: PoseCommentRequest, draft: PoseCommentDraft) -> None:
    status = str(payload.profile.get("injury_status") or "unconfirmed")
    if status == "none":
        return
    text = " ".join(
        [
            draft.summary,
            *draft.main_issues,
            *draft.suggestions,
            draft.next_session_advice,
        ]
    )
    if any(phrase in text for phrase in UNCONFIRMED_FORBIDDEN):
        raise AI_INVALID_OUTPUT


def _statistics(stats: dict) -> dict:
    fields = {
        "action_type",
        "view_angle",
        "valid_reps",
        "total_reps",
        "valid_duration_ms",
        "duration_ms",
        "quality_score",
        "data_status",
        "abandoned_count",
    }
    out = {key: stats[key] for key in fields if key in stats}
    out["issues"] = [
        {k: v for k, v in issue.items() if k in {"code", "severity", "count", "ratio"}}
        for issue in (stats.get("issues") or [])
        if isinstance(issue, dict)
    ]
    return out
