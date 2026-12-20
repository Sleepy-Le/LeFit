from __future__ import annotations

from fastapi import APIRouter, Depends, Request, Response
from langchain_core.messages import AIMessage, HumanMessage, SystemMessage

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import AI_INVALID_OUTPUT, SYSTEM_INTERNAL
from app.privacy import authorize
from app.prompts import load_prompt
from app.safety import require_enabled, review
from app.schemas.support import SummaryRequest, TitleRequest

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])


@router.post("/chat/title", dependencies=[Depends(authorize)])
async def generate_title(payload: TitleRequest, request: Request) -> dict:
    require_enabled("title")
    review(payload.question)
    title = await request.app.state.llm.acomplete(
        [
            SystemMessage(content=load_prompt("title")),
            HumanMessage(content=payload.question),
        ]
    )
    review(title)
    title = " ".join(title.strip().strip('"“”').split())
    if not title:
        raise AI_INVALID_OUTPUT
    return envelope(request, data={"title": title[:100]})


@router.post("/chat/summary", dependencies=[Depends(authorize)])
async def summarize(payload: SummaryRequest, request: Request) -> dict:
    require_enabled("summary")
    review([payload.previous_summary, [m.content for m in payload.messages]])
    messages = [SystemMessage(content=load_prompt("history_summary"))]
    if payload.previous_summary:
        messages.append(SystemMessage(content=f"旧摘要：{payload.previous_summary}"))
    for item in payload.messages:
        if item.role == "assistant":
            messages.append(AIMessage(content=item.content))
        else:
            messages.append(HumanMessage(content=item.content))

    summary = await request.app.state.llm.acomplete(messages)
    review(summary)
    summary = summary.strip()
    if not summary:
        raise AI_INVALID_OUTPUT
    return envelope(request, data={"summary": summary[:300]})


@router.delete("/threads/{thread_id}", status_code=204)
async def delete_thread(thread_id: str, request: Request) -> Response:
    checkpointer = getattr(request.app.state, "checkpointer", None)
    if checkpointer is not None:
        try:
            async_delete = getattr(checkpointer, "adelete_thread", None)
            if async_delete is not None:
                await async_delete(thread_id)
            else:
                checkpointer.delete_thread(thread_id)
        except Exception as exc:
            raise SYSTEM_INTERNAL from exc
    return Response(status_code=204)