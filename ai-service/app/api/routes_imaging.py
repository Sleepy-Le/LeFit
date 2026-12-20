from __future__ import annotations

import base64
import logging

from fastapi import APIRouter, Depends, Request

from app.api.envelope import envelope
from app.api.security import verify_internal_key
from app.errors import AI_CONFIG_MISSING, AI_STICKER_RENDER_FAILED, AppError
from app.privacy import authorize
from app.schemas.imaging import StickerRequest

logger = logging.getLogger(__name__)

router = APIRouter(prefix="/internal/v1", dependencies=[Depends(verify_internal_key)])


@router.post("/imaging/sticker", dependencies=[Depends(authorize)])
async def render_sticker(payload: StickerRequest, request: Request) -> dict:
    renderer = getattr(request.app.state, "sticker_renderer", None)
    go_client = getattr(request.app.state, "go_client", None)
    if renderer is None:
        raise AI_CONFIG_MISSING
    if go_client is None:
        raise AI_STICKER_RENDER_FAILED
    try:
        data = await go_client.get_image_file(payload.source_file_id, payload.request_id)
    except AppError:
        raise
    except Exception as exc:
        logger.warning(
            "load sticker source image failed",
        )
        raise AI_STICKER_RENDER_FAILED from exc
    try:
        result = renderer.render(data, payload.sticker_style, payload.style_version)
    except AppError:
        raise
    except Exception as exc:
        logger.warning(
            "sticker render failed",
        )
        raise AI_STICKER_RENDER_FAILED from exc
    return envelope(
        request,
        data={
            "image_base64": base64.b64encode(result.image_bytes).decode("ascii"),
            "mime_type": "image/png",
            "width": result.width,
            "height": result.height,
            "sha256": result.sha256,
            "low_confidence": result.low_confidence,
            "subject_ratio": result.subject_ratio,
            "style_version": result.style_version,
        },
    )