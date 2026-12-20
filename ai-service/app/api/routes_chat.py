from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import re
import time
from collections.abc import AsyncIterator

from fastapi import APIRouter, Depends, Request
from fastapi.responses import StreamingResponse
from langchain_core.callbacks import UsageMetadataCallbackHandler
from pydantic import ValidationError

from app import safety
from app.agents.capabilities import is_available
from app.agents.evidence import RECORD, RISK, Turn, public_topic, validate_text
from app.agents.general import build_general_messages
from app.agents.recall import MARK
from app.agents.tools import ToolLimitError
from app.api.envelope import request_id
from app.api.security import verify_internal_key
from app.errors import (
    AI_CAPABILITY_NOT_AVAILABLE,
    AI_CONFIG_MISSING,
    AI_INVALID_OUTPUT,
    AI_ROUTING_FAILED,
    AI_UPSTREAM_ERROR,
    AI_UPSTREAM_TIMEOUT,
    AppError,
)
from app.imaging.preprocess import prepare_for_vision
from app.privacy import authorize
from app.retrieval.citations import build_sources
from app.schemas.chat import ChatStreamRequest
from app.schemas.events import sse_event
from app.schemas.intent import IntentDecision

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])

NO_KNOWLEDGE_NOTICE = "知识库中没有相关资料。\n\n"


@router.post("/chat/stream", dependencies=[Depends(authorize)])
async def stream_chat(payload: ChatStreamRequest, http_request: Request) -> StreamingResponse:
    app = http_request.app.state
    rid = request_id(http_request) or payload.request_id
    turn = Turn(payload, rid, app)
    usage = UsageMetadataCallbackHandler()
    history = [item.model_dump(mode="json") for item in payload.history[-12:]]
    for item in history:
        item["content"] = item["content"][:1200]
    started = time.perf_counter()

    origin = "rule"

    async def decide():
        nonlocal origin
        if advice := safety.decision(turn.q):
            turn.intent = "risk_check"
            turn.answer = advice
            return
        safety.require_enabled("chat")
        if payload.image_file_id:
            safety.require_enabled("vision")
        safety.review(
            [
                [item["content"] for item in history],
                payload.history_summary,
                payload.resource.summary if payload.resource else "",
            ]
        )
        ref = payload.resource
        if ref and not RISK.search(turn.q):
            record, label = {
                "journal": ("journal", "手帐当日饮食与训练"),
                "equipment": ("catalog", "已发布器械"),
                "pose": ("pose", "指定的完整姿态报告"),
                "cycle": ("cycle", "当前待确认差异"),
            }[ref.kind]
            turn.add(record, label, ref.date, report=ref.id if record == "pose" else None)
            if turn.q == "这份记录有哪些需要核对的地方？":
                turn.answer = f"{ref.date} · {label}\n\n{ref.summary}"
                validate_text(turn.answer)
            return
        if not payload.image_file_id:
            try:
                await turn.direct()
            except (AppError, ToolLimitError, ValueError, KeyError, TypeError) as exc:
                turn.fail(exc)
        if turn.answer or turn.intent == "risk_check":
            return
        if RISK.search(turn.q):
            turn.intent = "risk_check"
            return
        try:
            raw = await app.intent_graph.ainvoke(
                {
                    "question": turn.q,
                    "history_summary": payload.history_summary,
                    "profile": None,
                    "has_image": bool(payload.image_file_id),
                },
                config={
                    "callbacks": [usage],
                    "configurable": {"thread_id": payload.thread_id, "history": history},
                },
            )
            decision = IntentDecision.model_validate(raw.get("decision") or {})
        except (ValidationError, AppError):
            raise
        except Exception as exc:
            raise AI_ROUTING_FAILED from exc
        turn.intent = decision.intent
        if decision.needs_clarification:
            origin = "ai_generated"
            turn.answer = decision.clarification_question or "请补充更多信息。"
            validate_text(turn.answer)
            turn.ask = True

    async def professional():
        nonlocal origin
        profile = None
        # Only these intents need private profile fields. Never checkpoint them.
        if turn.intent in {"training_plan", "risk_check", "nutrition"}:
            try:
                raw = await turn.tools.get_user_profile(turn.uid, rid)
            except AppError as exc:
                turn.fail(exc)
                return None, []
            fields = {
                "experience_level",
                "goal",
                "profile_completed",
                "weekly_training_days",
                "session_duration_min",
            }
            if turn.intent == "nutrition":
                fields.update(
                    {"gender", "birth_year", "height_cm", "current_weight_kg", "injury_status"}
                )
            else:
                fields.update({"injury_status", "active_conditions"})
            profile = {k: v for k, v in (raw or {}).items() if k in fields}
            if profile:
                turn.add(
                    "profile", "当前档案与限制" if turn.intent != "nutrition" else "当前档案与目标"
                )
        if (
            profile
            and turn.intent == "training_plan"
            and any(
                item.get("doctor_advice_summary") for item in profile.get("active_conditions") or []
            )
        ):
            turn.answer = "有医生限制，暂停制订计划，请先与医生核对。"
            turn.ask = True
            return None, []
        if (
            turn.intent == "risk_check"
            and re.search("疼|痛|眩晕|肿胀|不适", turn.q)
            and not (profile or {}).get("active_conditions")
        ):
            turn.answer = "请停止相关运动，先由医生评估不适，出现严重症状请立即寻求紧急救助。"
            return None, []
        vision = None
        if turn.intent == "nutrition" and payload.image_file_id:
            origin = "ai_estimate"
            vision = await _recognize_chat_image(http_request, payload, rid)
            if vision.get("needs_clarification"):
                turn.answer = vision.get("clarification_question") or "请说明图片中需要识别的内容。"
                validate_text(turn.answer)
                turn.ask = True
                return None, []
        try:
            await turn.prepare()
        except (AppError, ValueError, KeyError, TypeError) as exc:
            turn.fail(exc)
        if turn.answer:
            return None, []
        graph_result = await app.professional_graph.ainvoke(
            {
                "question": turn.q,
                "intent": turn.intent,
                "user_id": turn.uid,
                "request_id": rid,
                "equipment_id": payload.equipment_id,
                "image_file_id": payload.image_file_id,
                "vision_result": vision,
                "profile": profile,
                "history_summary": payload.history_summary,
                "history": history,
                "tools": turn.tools,
                "facts": turn.facts,
            },
            config={"callbacks": [usage]},
        )
        origin = graph_result.get("origin") or ("ai_estimate" if vision else "ai_generated")
        outcome = graph_result.get("outcome") or {}
        turn.answer = str(outcome.get("content") or "").strip()
        turn.ask = bool(outcome.get("needs_clarification"))
        if turn.ask:
            turn.answer = outcome.get("clarification_question") or turn.answer or "请补充更多信息。"
            validate_text(turn.answer)
            return None, []
        structured = outcome.get("structured")
        if not turn.answer or not isinstance(structured, dict):
            raise AI_INVALID_OUTPUT
        validate_text(turn.answer)
        if turn.facts and re.search(
            r"(?:已完成|实际完成|记录了|摄入了|有效组数为|训练了)\s*\d+", turn.answer
        ):
            raise AI_INVALID_OUTPUT
        validate_text(
            json.dumps(
                {
                    k: v
                    for k, v in structured.items()
                    if k not in ("sources", "source_chunk_ids", "items")
                },
                ensure_ascii=False,
            )
        )
        if turn.intent == "exercise_guide":
            ctx = graph_result.get("equipment_context") or {}
            if ctx.get("items") or ctx.get("exercises") or ctx.get("id"):
                turn.add("catalog", "已发布动作与器械目录")
            else:
                turn.missing("匹配的已发布动作或器械")
        if "food" in turn.facts and turn.incomplete() and RECORD.search(turn.q) and not vision:
            if re.search("全天.*(不足|吃少|超标|足够)|摄入不足|吃得太少", turn.answer):
                raise AI_INVALID_OUTPUT
            turn.answer = "饮食记录不完整，无法判断全天摄入是否足够。\n\n" + turn.answer
        if turn.facts.get("historical_preferences"):
            turn.answer = MARK + "历史偏好仅供参考，以当前记录和限制为准。\n\n" + turn.answer
        return structured, graph_result.get("sources") or []

    async def generate():
        nonlocal origin
        await decide()
        if not is_available(turn.intent) and not (
            turn.answer and turn.intent == "risk_check" and origin == "rule"
        ):
            raise AI_CAPABILITY_NOT_AVAILABLE
        yield sse_event(
            "meta",
            {
                "message_id": payload.assistant_message_id,
                "session_id": payload.session_id,
                "selected_agent": turn.intent,
                "request_id": rid,
            },
        )
        parts = []
        counts = {}
        structured = None
        sources = []
        if not turn.answer and turn.intent == "general":
            topic = public_topic(turn.q, turn.intent)
            smalltalk = payload.resource is not None or bool(
                re.fullmatch(
                    r"(你[好呀]|您好|嗨|早上好|谢谢你?|再见|晚安|hi|hello)[！!。~～呀 ]*",
                    turn.q,
                    re.I,
                )
            )
            items = []
            if not smalltalk:
                items = (await turn.tools.search_knowledge(topic, rid)).items
            if items:
                sources = build_sources(items)
                safety.review([sources, [item.text for item in items]])
            trimmed = payload.model_copy(
                update={
                    "history": [
                        x.model_copy(update={"content": x.content[:1200]})
                        for x in payload.history[-12:]
                    ]
                }
            )
            stream = app.llm.astream(
                build_general_messages(trimmed, None, None if smalltalk else items), counts
            )
            origin = "ai_generated"
            size = 0
            notice = ""
            try:
                async for delta in stream:
                    if not items and not smalltalk and not notice and delta.strip():
                        notice = NO_KNOWLEDGE_NOTICE
                        parts.append(notice)
                    size += len(delta.encode())
                    if size > safety.MAX_BYTES or len(parts) >= 4096:
                        raise AI_INVALID_OUTPUT
                    parts.append(delta)
            finally:
                with contextlib.suppress(Exception):
                    await stream.aclose()
            if not "".join(parts).strip():
                raise AI_UPSTREAM_ERROR
            turn.answer = "".join(parts)
            validate_text(turn.answer)
        else:
            if not turn.answer:
                try:
                    structured, sources = await professional()
                except ToolLimitError as exc:
                    turn.fail(exc)
            if not turn.ask:
                parts = [turn.answer]
        result = {
            "origin": origin,
            "review_version": safety.VERSION,
            "content": turn.answer,
            "intent": turn.intent,
            "needs_clarification": turn.ask,
            "clarification_question": turn.answer if turn.ask else None,
            "structured": structured,
            "plan_id": None,
        }
        if evidence := turn.evidence(structured is not None):
            result["evidence"] = evidence
        safety.review([sources, result])
        if turn.intent == "risk_check" and structured and re.search("疼|痛|眩晕|肿胀|不适", turn.q):
            if structured.get("level") not in ("high", "contraindicated"):
                raise AI_INVALID_OUTPUT
        if sources:
            yield sse_event("sources", {"items": sources})
        for part in parts:
            yield sse_event("delta", {"content": part})
        yield sse_event("result", result)
        for key in ("input_tokens", "output_tokens"):
            for value in usage.usage_metadata.values():
                counts[key] = (counts.get(key) or 0) + value.get(key, 0)
        elapsed = int((time.perf_counter() - started) * 1000)
        logger.info(
            "chat steps=%d tokens_in=%s tokens_out=%s duration_ms=%d",
            turn.tools.steps,
            counts.get("input_tokens"),
            counts.get("output_tokens"),
            elapsed,
        )
        yield sse_event(
            "done",
            {
                "message_id": payload.assistant_message_id,
                "finish_reason": "completed",
                "input_tokens": counts.get("input_tokens"),
                "output_tokens": counts.get("output_tokens"),
                "duration_ms": elapsed,
            },
        )

    async def events() -> AsyncIterator[str]:
        try:
            async with asyncio.timeout(80):
                async with contextlib.aclosing(generate()) as stream:
                    async for event in stream:
                        yield event
        except AppError as exc:
            yield sse_event("error", _error_payload(exc, rid))
        except ValidationError:
            yield sse_event("error", _error_payload(AI_INVALID_OUTPUT, rid))
        except TimeoutError:
            yield sse_event("error", _error_payload(AI_UPSTREAM_TIMEOUT, rid))
        except Exception as exc:
            logger.warning("chat failed type=%s", type(exc).__name__)
            yield sse_event("error", _error_payload(AI_UPSTREAM_ERROR, rid))

    return StreamingResponse(
        events(),
        media_type="text/event-stream",
        headers={
            "Cache-Control": "no-cache",
            "X-Accel-Buffering": "no",
        },
    )


async def _recognize_chat_image(
    request: Request,
    payload: ChatStreamRequest,
    rid: str,
) -> dict:
    vision = getattr(request.app.state, "vision_client", None)
    go_client = getattr(request.app.state, "go_client", None)
    if vision is None or go_client is None:
        raise AI_CONFIG_MISSING
    raw = await go_client.get_image_file(payload.image_file_id or 0, rid)
    prepared = prepare_for_vision(raw)
    result = await vision.recognize(
        prepared.data,
        prepared.mime_type,
        payload.intent_question,
        rid,
    )
    safety.review(result.model_dump(mode="json"))
    items = []
    for index, item in enumerate(result.items):
        value = item.model_dump(mode="json")
        if not value.get("item_key"):
            value["item_key"] = str(index)
        items.append(value)
    return {
        "items": items,
        **result.totals(),
        "assumptions": result.assumptions,
        "needs_clarification": result.needs_clarification,
        "clarification_question": result.clarification_question,
    }


def _error_payload(error: AppError, rid: str) -> dict:
    return {
        "code": error.code,
        "error_key": error.error_key,
        "message": error.message,
        "request_id": rid,
    }
