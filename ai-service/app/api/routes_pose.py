from __future__ import annotations

from fastapi import APIRouter, Depends, Request

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import AI_CONFIG_MISSING
from app.privacy import authorize
from app.safety import require_enabled, review
from app.schemas.pose import PoseCommentRequest

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])


@router.post("/pose/comment", dependencies=[Depends(authorize)])
async def pose_comment(payload: PoseCommentRequest, request: Request) -> dict:
    require_enabled("pose")
    review(payload.model_dump(mode="json"))
    agent = getattr(request.app.state, "pose_report_agent", None)
    if agent is None:
        raise AI_CONFIG_MISSING
    draft = await agent.run(payload)
    review(draft.model_dump(mode="json"))
    return envelope(
        request,
        data={
            "comment": draft.model_dump(mode="json"),
            "model": request.app.state.settings.text_model,
        },
    )