from __future__ import annotations

import logging

from fastapi import APIRouter, Depends, Request

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import (
    AI_CONFIG_MISSING,
    AI_VISION_FAILED,
    AI_VISION_NO_FOOD,
    AppError,
)
from app.imaging.preprocess import prepare_for_vision
from app.privacy import authorize
from app.safety import require_enabled, review
from app.schemas.vision import VisionRecognizeRequest

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])


@router.post("/vision/recognize", dependencies=[Depends(authorize)])
async def recognize_food(payload: VisionRecognizeRequest, request: Request) -> dict:
    require_enabled("vision")
    review(payload.question)
    vision = getattr(request.app.state, "vision_client", None)
    go_client = getattr(request.app.state, "go_client", None)
    if vision is None:
        raise AI_CONFIG_MISSING
    if go_client is None:
        raise AI_VISION_FAILED
    try:
        raw = await go_client.get_image_file(payload.file_id, payload.request_id)
    except AppError:
        raise
    except Exception as exc:
        logger.warning(
            "load vision image failed",
            extra={"request_id": payload.request_id, "file_id": payload.file_id},
        )
        raise AI_VISION_FAILED from exc

    prepared = prepare_for_vision(raw)
    try:
        result = await vision.recognize(
            prepared.data,
            prepared.mime_type,
            payload.question,
            payload.request_id,
        )
    except AppError:
        raise
    except Exception as exc:
        logger.warning(
            "vision recognition failed",
            extra={"request_id": payload.request_id, "file_id": payload.file_id},
        )
        raise AI_VISION_FAILED from exc

    review(result.model_dump(mode="json"))
    if not result.items and not result.needs_clarification:
        raise AI_VISION_NO_FOOD

    items = []
    for index, item in enumerate(result.items):
        value = item.model_dump(mode="json")
        if not value.get("item_key"):
            value["item_key"] = str(index)
        items.append(value)
    totals = result.totals()
    return envelope(
        request,
        data={
            "items": items,
            **totals,
            "assumptions": result.assumptions,
            "needs_clarification": result.needs_clarification,
            "clarification_question": result.clarification_question,
            "model": request.app.state.settings.vision_model,
        },
    )