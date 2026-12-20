from __future__ import annotations

import json
import logging
from collections.abc import Awaitable, Callable
from typing import Any, TypedDict

import httpx
from langchain_core.messages import AIMessage, BaseMessage, HumanMessage, SystemMessage
from langchain_core.runnables import RunnableConfig
from langgraph.graph import END, StateGraph
from openai import APITimeoutError
from pydantic import ValidationError

from app.agents.capabilities import PROFESSIONAL_INTENTS
from app.errors import (
    AI_INVALID_OUTPUT,
    AI_ROUTING_FAILED,
    AI_UPSTREAM_TIMEOUT,
    AppError,
)
from app.privacy import profile_fields
from app.prompts import load_prompt
from app.schemas.intent import IntentDecision

IntentClassifier = Callable[[list[BaseMessage]], Awaitable[IntentDecision]]

logger = logging.getLogger(__name__)


class IntentState(TypedDict, total=False):
    question: str
    history_summary: str | None
    profile: dict[str, Any] | None
    has_image: bool
    decision: dict[str, Any]
    route: str


class StructuredIntentClassifier:
    def __init__(self, llm: Any) -> None:
        self._chain = llm.with_structured_output(IntentDecision, method="function_calling")

    async def __call__(self, messages: list[BaseMessage]) -> IntentDecision:
        result: Any = None
        for attempt in range(2):
            try:
                result = await self._chain.ainvoke(messages)
                break
            except (APITimeoutError, httpx.TimeoutException) as exc:
                raise AI_UPSTREAM_TIMEOUT from exc
            except ValidationError as exc:
                raise AI_INVALID_OUTPUT from exc
            except AppError:
                raise
            except Exception as exc:
                if attempt == 0:
                    logger.warning("intent classification attempt failed; retrying")
                    continue
                logger.warning("intent classification failed")
                raise AI_ROUTING_FAILED from exc
        if isinstance(result, IntentDecision):
            return result
        return IntentDecision.model_validate(result)


def build_intent_messages(
    question: str,
    history_summary: str | None,
    history: list[dict[str, Any]],
    profile: dict[str, Any] | None,
    has_image: bool = False,
) -> list[BaseMessage]:
    messages: list[BaseMessage] = [SystemMessage(content=load_prompt("intent"))]
    if has_image:
        messages.append(
            HumanMessage(
                content=(
                    "当前消息附带一张图片。图片可能是食物、物品、截图或无关照片，"
                    "不必然是食物或打卡对象；无法判断用途时先追问，不要强行归为 nutrition。"
                )
            )
        )
    if profile:
        messages.append(
            HumanMessage(
                content=(
                    "用户档案快照（仅作背景，不得仅因档案有伤病就改变当前问题的分类）："
                    f"{json.dumps(profile_fields(profile), ensure_ascii=False)}"
                )
            )
        )
    else:
        messages.append(
            HumanMessage(content="用户档案未获取或未完成；伤病状态未知，不要默认用户健康。")
        )
    if history_summary:
        messages.append(HumanMessage(content=f"此前对话摘要：{history_summary}"))
    if history:
        messages.append(
            HumanMessage(
                content=(
                    "以下历史仅用于理解指代；当前问题的主题优先，"
                    "不得因为历史中出现饮食、伤病或计划话题就把当前无关问题归入同一 intent。"
                )
            )
        )
    for item in history[-4:]:
        content = str(item.get("content", ""))
        if not content:
            continue
        if item.get("role") == "assistant":
            messages.append(AIMessage(content=content))
        else:
            messages.append(HumanMessage(content=content))
    messages.append(HumanMessage(content=question))
    return messages


def route_decision(state: IntentState) -> str:
    decision = IntentDecision.model_validate(state.get("decision") or {})
    if decision.needs_clarification:
        return "clarify"
    if decision.intent == "general":
        return "general"
    if decision.intent in PROFESSIONAL_INTENTS:
        return decision.intent
    return "unavailable"


def build_intent_graph(classifier: IntentClassifier, checkpointer: Any = None):
    async def classify(state: IntentState, config: RunnableConfig) -> dict[str, Any]:
        configurable = config.get("configurable", {})
        history = configurable.get("history", [])
        messages = build_intent_messages(
            state["question"],
            state.get("history_summary"),
            history,
            state.get("profile"),
            bool(state.get("has_image")),
        )
        decision = await classifier(messages)
        if not isinstance(decision, IntentDecision):
            decision = IntentDecision.model_validate(decision)
        payload = decision.model_dump()
        return {"decision": payload, "route": route_decision({"decision": payload})}

    graph = StateGraph(IntentState)
    graph.add_node("classify", classify)
    graph.set_entry_point("classify")
    graph.add_conditional_edges(
        "classify",
        route_decision,
        {
            "general": END,
            "clarify": END,
            "training_plan": END,
            "nutrition": END,
            "exercise_guide": END,
            "risk_check": END,
            "unavailable": END,
        },
    )
    return graph.compile(checkpointer=checkpointer)
