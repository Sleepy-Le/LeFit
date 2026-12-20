from __future__ import annotations

import base64
import json
import logging
from typing import Any

import httpx
from langchain_core.messages import HumanMessage, SystemMessage
from langchain_openai import ChatOpenAI
from openai import APIStatusError, APITimeoutError
from pydantic import ValidationError

from app.config import Settings
from app.errors import (
    AI_CONFIG_MISSING,
    AI_INVALID_OUTPUT,
    AI_UPSTREAM_TIMEOUT,
    AI_VISION_FAILED,
)
from app.privacy import provider_check
from app.prompts import load_prompt
from app.schemas.nutrition import NutritionRecognition

logger = logging.getLogger(__name__)


class VisionClient:
    def __init__(self, settings: Settings) -> None:
        self._api_key = settings.vision_api_key
        self._model = ChatOpenAI(
            http_async_client=httpx.AsyncClient(event_hooks={"request": [provider_check]}),
            model=settings.vision_model,
            api_key=settings.vision_api_key or "missing",
            base_url=settings.vision_base_url,
            timeout=settings.vision_timeout_seconds,
            max_retries=settings.vision_max_retries,
            temperature=0,
        )

    async def recognize(
        self,
        data: bytes,
        mime_type: str,
        question: str,
        request_id: str,
    ) -> NutritionRecognition:
        if not self._api_key:
            raise AI_CONFIG_MISSING
        encoded = base64.b64encode(data).decode("ascii")
        text = (question or "").strip() or "请识别图片中的食物或物品，并给出热量估算。"
        messages = [
            SystemMessage(content=load_prompt("nutrition_recognition")),
            HumanMessage(
                content=[
                    {"type": "text", "text": text},
                    {
                        "type": "image_url",
                        "image_url": {"url": f"data:{mime_type};base64,{encoded}"},
                    },
                ]
            ),
        ]
        try:
            response = await self._model.ainvoke(messages)
        except (APITimeoutError, httpx.TimeoutException) as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except APIStatusError as exc:
            logger.warning(
                "vision provider status error",
                extra={"request_id": request_id, "status": exc.status_code},
            )
            raise AI_VISION_FAILED from exc
        except Exception as exc:
            logger.warning(
                "vision provider call failed",
                extra={"request_id": request_id},
            )
            raise AI_VISION_FAILED from exc
        content = _text_content(response.content)
        if not content.strip():
            raise AI_INVALID_OUTPUT
        try:
            return NutritionRecognition.model_validate_json(_extract_json(content))
        except (ValidationError, json.JSONDecodeError, ValueError) as exc:
            logger.warning(
                "vision output validation failed",
                extra={"request_id": request_id},
            )
            raise AI_INVALID_OUTPUT from exc

    async def aclose(self) -> None:
        client = getattr(self._model, "root_async_client", None) or getattr(
            self._model, "async_client", None
        )
        close = getattr(client, "close", None)
        if close is not None:
            await close()


def _text_content(content: Any) -> str:
    if isinstance(content, str):
        return content
    if not isinstance(content, list):
        return ""
    parts: list[str] = []
    for block in content:
        if isinstance(block, str):
            parts.append(block)
        elif isinstance(block, dict) and block.get("type") in {"text", "text_delta"}:
            value = block.get("text")
            if isinstance(value, str):
                parts.append(value)
    return "".join(parts)


def _extract_json(value: str) -> str:
    text = value.strip()
    if text.startswith("```"):
        lines = text.splitlines()
        if len(lines) >= 2:
            text = "\n".join(lines[1:-1] if lines[-1].strip() == "```" else lines[1:])
    start = text.find("{")
    end = text.rfind("}")
    if start < 0 or end <= start:
        raise ValueError("no JSON object in vision response")
    return text[start : end + 1]
