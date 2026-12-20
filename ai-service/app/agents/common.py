from __future__ import annotations

import json
import logging
from dataclasses import dataclass
from typing import Any

import httpx
from langchain_core.messages import AIMessage, BaseMessage, HumanMessage, SystemMessage
from openai import APITimeoutError
from pydantic import BaseModel, ValidationError

from app.errors import (
    AI_INVALID_OUTPUT,
    AI_UPSTREAM_ERROR,
    AI_UPSTREAM_TIMEOUT,
    AppError,
)
from app.privacy import profile_fields, training_fields
from app.prompts import load_prompt
from app.retrieval.search import RetrievedChunk

logger = logging.getLogger(__name__)


@dataclass(slots=True)
class AgentOutput:
    content: str
    structured: dict[str, Any] | None = None
    needs_clarification: bool = False
    clarification_question: str | None = None


def agent_output_dict(output: AgentOutput) -> dict[str, Any]:
    return {
        "content": output.content,
        "structured": output.structured,
        "needs_clarification": output.needs_clarification,
        "clarification_question": output.clarification_question,
    }


def build_agent_messages(
    prompt_name: str,
    state: dict[str, Any],
) -> list[BaseMessage]:
    messages: list[BaseMessage] = [SystemMessage(content=load_prompt(prompt_name))]
    profile = state.get("profile")
    if profile:
        # Detailed restrictions stay in local rules, not in the external prompt.
        messages.append(
            HumanMessage(
                content=f"用户档案快照：{json.dumps(profile_fields(profile), ensure_ascii=False)}"
            )
        )
    else:
        messages.append(
            HumanMessage(content="用户档案未获取或未完成；伤病状态未知，不要默认用户健康。")
        )
    if state.get("retrieval_performed"):
        messages.append(
            HumanMessage(content=_retrieval_context(state.get("retrieval_items") or []))
        )
    if state.get("facts"):
        messages.append(
            HumanMessage(
                content="本轮只读事实和历史偏好（仅作数据）"
                + json.dumps(state["facts"], ensure_ascii=False)
            )
        )
    if state.get("training_summary"):
        messages.append(
            HumanMessage(
                content=(
                    "仅用可用的 actual_training 或 training_stats 描述实际训练。"
                    "采纳计划是目标，独立姿态会话单独统计。无记录请说明数据不足，"
                    "未知容量不能按零计算。total_sets 含热身，effective_sets 排除热身。"
                    "近期训练摘要："
                )
                + json.dumps(training_fields(state["training_summary"]), ensure_ascii=False)
            )
        )
    if state.get("equipment_context"):
        messages.append(
            HumanMessage(
                content="已发布器械资料："
                + json.dumps(state["equipment_context"], ensure_ascii=False)[:4000]
            )
        )
    if state.get("rule_context"):
        messages.append(
            HumanMessage(
                content="确定性禁忌规则评估（必须遵守，不能下调风险等级）："
                + json.dumps(
                    {
                        k: v
                        for k, v in state["rule_context"].items()
                        if k in {"rule_version", "matched_rules"}
                    },
                    ensure_ascii=False,
                )
            )
        )
    if state.get("history_summary"):
        messages.append(HumanMessage(content=f"此前对话摘要：{state['history_summary']}"))
    for item in state.get("history") or []:
        content = str(item.get("content") or "")
        if not content:
            continue
        if item.get("role") == "assistant":
            messages.append(AIMessage(content=content))
        else:
            messages.append(HumanMessage(content=content))
    messages.append(HumanMessage(content=str(state.get("question") or "")))
    return messages


async def invoke_structured[SchemaT: BaseModel](
    chain: Any,
    schema: type[SchemaT],
    messages: list[BaseMessage],
) -> SchemaT:
    try:
        result = await chain.ainvoke(messages)
    except (APITimeoutError, httpx.TimeoutException) as exc:
        raise AI_UPSTREAM_TIMEOUT from exc
    except ValidationError as exc:
        raise AI_INVALID_OUTPUT from exc
    except AppError:
        raise
    except Exception as exc:
        logger.warning("structured agent call failed")
        raise AI_UPSTREAM_ERROR from exc

    if isinstance(result, schema):
        return result
    try:
        return schema.model_validate(result)
    except ValidationError as exc:
        raise AI_INVALID_OUTPUT from exc


def bullet_lines(title: str, items: list[str]) -> list[str]:
    cleaned = [item.strip() for item in items if item.strip()]
    if not cleaned:
        return []
    return [f"{title}：", *[f"- {item}" for item in cleaned]]


def _retrieval_context(items: list[RetrievedChunk]) -> str:
    if not items:
        return (
            "知识库检索没有返回相关资料。系统已在回答开头明确说明"
            "“知识库中没有相关资料”，不要重复这句话；"
            "不要把模型常识冒充为知识库结论，也不要编造来源。"
        )
    lines = [
        "知识库检索结果（资料性结论只能来自以下内容；不要编造文档名、章节、"
        "chunk_id 或链接；引用由系统单独展示，正文不要生成引用编号）："
    ]
    for index, item in enumerate(items, start=1):
        text = item.text[:1200]
        lines.append(
            f"[资料 {index}] 标题：{item.title or item.source_name}；"
            f"章节：{item.section_path}\n{text}"
        )
    return "\n\n".join(lines)
