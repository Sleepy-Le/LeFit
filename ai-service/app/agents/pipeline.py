from __future__ import annotations

import logging
from collections.abc import Mapping
from typing import Any, Protocol, TypedDict

from langgraph.graph import END, StateGraph

from app.agents.common import AgentOutput, agent_output_dict
from app.agents.evidence import ACTIONS, public_topic
from app.agents.exercise_guide import ExerciseGuideAgent
from app.agents.nutrition import NutritionAgent
from app.agents.plan import TrainingPlanAgent
from app.agents.risk_check import LEVEL_LABELS, RiskCheckAgent
from app.agents.tools import ToolLimitError
from app.errors import AI_INVALID_OUTPUT, AppError
from app.retrieval.citations import build_sources
from app.retrieval.search import RetrievedChunk
from app.rules.engine import RuleSet, RuleViolation
from app.safety import review

logger = logging.getLogger(__name__)

NO_KNOWLEDGE_NOTICE = "知识库中没有相关资料。\n\n"


class ProfessionalAgent(Protocol):
    async def run(self, state: dict[str, Any]) -> AgentOutput: ...


class ProfessionalState(TypedDict, total=False):
    origin: str
    question: str
    intent: str
    user_id: int
    request_id: str
    equipment_id: int | None
    profile: dict[str, Any] | None
    history_summary: str | None
    history: list[dict[str, Any]]
    tools: Any
    retrieval_performed: bool
    retrieval_items: list[RetrievedChunk]
    sources: list[dict[str, Any]]
    training_summary: dict[str, Any]
    equipment_context: dict[str, Any]
    rule_context: dict[str, Any]
    rule_assessment: dict[str, Any]
    vision_result: dict[str, Any] | None
    outcome: dict[str, Any]
    facts: dict[str, Any]


def build_professional_agents(llm: Any) -> dict[str, ProfessionalAgent]:
    return {
        "training_plan": TrainingPlanAgent(llm),
        "nutrition": NutritionAgent(llm),
        "exercise_guide": ExerciseGuideAgent(llm),
        "risk_check": RiskCheckAgent(llm),
    }


def build_professional_graph(
    agents: Mapping[str, ProfessionalAgent],
    rules: RuleSet | None = None,
):
    def prepare(state: ProfessionalState) -> dict[str, Any]:
        intent = str(state.get("intent") or "")
        if intent not in agents:
            question = "该能力暂未开放。"
            return {
                "origin": "rule",
                "outcome": agent_output_dict(
                    AgentOutput(
                        content=question,
                        needs_clarification=True,
                        clarification_question=question,
                    )
                ),
            }
        if intent == "risk_check" and rules is not None:
            assessment = rules.assess_risk(state.get("profile"), str(state.get("question") or ""))
            if assessment:
                return {"rule_context": assessment, "rule_assessment": assessment}
        question = requirement_question(intent, state.get("profile"))
        if question:
            return {
                "origin": "rule",
                "outcome": agent_output_dict(
                    AgentOutput(
                        content=question,
                        needs_clarification=True,
                        clarification_question=question,
                    )
                ),
            }
        return {}

    def route_after_prepare(state: ProfessionalState) -> str:
        if state.get("outcome"):
            return "clarify"
        return "retrieve"

    async def retrieve(state: ProfessionalState) -> dict[str, Any]:
        tools = state.get("tools")
        if tools is None:
            return {}
        outcome = await tools.search_knowledge(
            public_topic(state.get("question", ""), state["intent"]),
            str(state.get("request_id") or ""),
        )
        return {
            "retrieval_performed": True,
            "retrieval_items": outcome.items,
            "sources": build_sources(outcome.items),
        }

    async def collect(state: ProfessionalState) -> dict[str, Any]:
        tools = state.get("tools")
        intent = str(state.get("intent") or "")
        request_id = str(state.get("request_id") or "")
        user_id = int(state.get("user_id") or 0)
        if intent == "training_plan":
            if state.get("facts"):
                summary = None  # Already included in the current fact window.
            elif tools is None:
                summary = {"available": False, "reason": "TOOL_UNAVAILABLE"}
            else:
                try:
                    summary = await tools.get_recent_sessions(user_id, request_id)
                except (AppError, ToolLimitError):
                    summary = {"available": False, "reason": "TOOL_UNAVAILABLE"}
            updates: dict[str, Any] = {"training_summary": summary}
            if rules is not None:
                updates["rule_context"] = rules.plan_context(state.get("profile"))
            return updates
        if intent == "exercise_guide":
            if tools is None:
                return {}
            equipment_id = state.get("equipment_id")
            try:
                if equipment_id:
                    detail = await tools.get_published_equipment(int(equipment_id), request_id)
                    context = detail or {
                        "available": False,
                        "reason": "EQUIPMENT_NOT_AVAILABLE",
                    }
                elif action := next((a for a in ACTIONS if a in state["question"]), None):
                    context = {
                        "exercises": await tools.search_published_exercises(action, request_id)
                    }
                else:
                    items = await tools.search_published_equipment(
                        public_topic(state["question"], intent).split()[0], request_id
                    )
                    context = {"items": items}
                    if not items:
                        context["exercises"] = await tools.search_published_exercises(
                            public_topic(state["question"], intent).split()[0], request_id
                        )
            except ToolLimitError:
                raise
            except AppError:
                context = {"available": False, "reason": "TOOL_UNAVAILABLE"}
            return {"equipment_context": context}
        return {}

    def route_to_agent(state: ProfessionalState) -> str:
        return str(state.get("intent") or "")

    def agent_node(intent: str):
        async def run(state: ProfessionalState) -> dict[str, Any]:
            if intent == "exercise_guide" and state.get("retrieval_performed"):
                ctx = state.get("equipment_context") or {}
                if not (
                    ctx.get("id")
                    or ctx.get("items")
                    or ctx.get("exercises")
                    or state.get("retrieval_items")
                ):
                    question = (
                        "未找到可核对的动作教学资料，请补充动作全名或从器械库选择已发布器械。"
                    )
                    return {
                        "origin": "rule",
                        "outcome": agent_output_dict(
                            AgentOutput(
                                content=question,
                                needs_clarification=True,
                                clarification_question=question,
                            )
                        ),
                    }
            review(
                [
                    state.get("sources"),
                    [item.text for item in state.get("retrieval_items") or []],
                    state.get("equipment_context"),
                    state.get("facts"),
                    state.get("vision_result"),
                ]
            )
            output = await agents[intent].run(dict(state))
            return {
                "outcome": agent_output_dict(output),
                "origin": "ai_estimate" if state.get("vision_result") else "ai_generated",
            }

        return run

    def finalize(state: ProfessionalState) -> dict[str, Any]:
        outcome = dict(state.get("outcome") or {})
        structured = outcome.get("structured")
        items = state.get("retrieval_items") or []
        if isinstance(structured, dict):
            if state.get("intent") in {"training_plan", "exercise_guide"}:
                structured["source_chunk_ids"] = [item.chunk_id for item in items]
            elif state.get("intent") == "risk_check":
                structured["sources"] = [
                    {
                        "kind": "knowledge",
                        "doc_id": item.doc_id,
                        "chunk_id": item.chunk_id,
                        "title": item.title or item.source_name,
                        "section_path": item.section_path,
                    }
                    for item in items
                ]
            if rules is not None and state.get("intent") == "training_plan":
                try:
                    original = structured
                    structured = rules.apply_plan(structured, state.get("profile"))
                    if structured.get("days") != original.get("days"):
                        outcome["content"] = "已按当前限制调整动作，请核对下方计划和注意事项。"
                except RuleViolation as exc:
                    raise AI_INVALID_OUTPUT from exc
            if rules is not None and state.get("intent") == "risk_check":
                assessment = state.get("rule_assessment")
                if assessment:
                    structured["reasons"] = []
                    structured["alternatives"] = []
                structured = rules.enforce_risk(structured, assessment)
                if assessment or structured.get("level") in {"high", "contraindicated"}:
                    level = LEVEL_LABELS[structured["level"]]
                    structured["see_doctor"] = True
                    structured["alternatives"] = []
                    outcome["content"] = (
                        f"风险等级：{level}。请暂停相关动作，先由专业人员核对限制。"
                    )

        if state.get("retrieval_performed") and not items:
            content = str(outcome.get("content") or "")
            outcome["content"] = NO_KNOWLEDGE_NOTICE + content
        outcome["structured"] = structured
        return {"outcome": outcome, "sources": state.get("sources") or []}

    graph = StateGraph(ProfessionalState)
    graph.add_node("prepare", prepare)
    graph.add_node("retrieve", retrieve)
    graph.add_node("collect", collect)
    graph.add_node("finalize", finalize)
    for intent in agents:
        graph.add_node(intent, agent_node(intent))
        graph.add_edge(intent, "finalize")
    graph.set_entry_point("prepare")
    graph.add_conditional_edges(
        "prepare",
        route_after_prepare,
        {"clarify": END, "retrieve": "retrieve"},
    )
    graph.add_edge("retrieve", "collect")
    graph.add_conditional_edges(
        "collect",
        route_to_agent,
        {intent: intent for intent in agents},
    )
    graph.add_edge("finalize", END)
    return graph.compile()


def requirement_question(intent: str, profile: dict[str, Any] | None) -> str | None:
    if intent in {"exercise_guide", "nutrition"}:
        return None

    if not profile or not profile.get("profile_completed"):
        if intent == "risk_check":
            return (
                "为了评估动作风险，请先完成健身档案（经验等级和训练目标），再说明具体伤病或不适。"
            )
        return (
            "请先在“训练档案”中完成目标、经验等级、每周训练天数和单次训练时长，我再为你制定计划。"
        )

    missing: list[str] = []
    labels = {
        "experience_level": "经验等级",
        "goal": "训练目标",
        "weekly_training_days": "每周训练天数",
        "session_duration_min": "单次训练时长",
    }
    fields = ["experience_level", "goal"]
    if intent == "training_plan":
        fields.extend(["weekly_training_days", "session_duration_min"])
    for field in fields:
        value = profile.get(field)
        if value is None or value == "" or (isinstance(value, int) and value <= 0):
            missing.append(labels[field])
    if missing:
        if intent == "risk_check":
            return f"为了评估动作风险，请先补充：{'、'.join(missing)}。"
        return f"为了制定训练计划，请先补充：{'、'.join(missing)}。"

    injury_status = str(profile.get("injury_status") or "unconfirmed")
    if injury_status == "unconfirmed":
        if intent == "risk_check":
            return "请先确认你是否有伤病或医生限制，或说明具体疼痛部位和症状，我再评估动作风险。"
        return "在制定训练计划前，请先确认：你是否有伤病或医生限制？"

    if intent == "risk_check":
        active = profile.get("active_conditions") or []
        if injury_status != "has_conditions" or not active:
            return "请说明具体的伤病部位、症状和医生限制，我才能评估这个动作的风险。"
    return None
