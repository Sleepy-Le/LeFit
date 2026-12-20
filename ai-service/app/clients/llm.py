from __future__ import annotations

from collections.abc import AsyncIterator
from typing import Any

import httpx
from langchain_core.messages import BaseMessage
from langchain_openai import ChatOpenAI
from openai import APIStatusError, APITimeoutError

from app.config import Settings
from app.errors import AI_CONFIG_MISSING, AI_UPSTREAM_ERROR, AI_UPSTREAM_TIMEOUT
from app.privacy import provider_check


class LLMClient:
    def __init__(self, settings: Settings) -> None:
        try:
            self._model = ChatOpenAI(
                http_async_client=httpx.AsyncClient(event_hooks={"request": [provider_check]}),
                model=settings.text_model,
                api_key=settings.model_api_key,
                base_url=settings.model_base_url,
                timeout=settings.model_timeout_seconds,
                max_retries=0,
                max_tokens=4096,
                temperature=settings.model_temperature,
                streaming=True,
                stream_usage=True,
            )
        except Exception as exc:
            raise AI_CONFIG_MISSING from exc

    @property
    def model(self) -> ChatOpenAI:
        return self._model

    async def astream(
        self,
        messages: list[BaseMessage],
        usage_out: dict[str, int | None] | None = None,
    ) -> AsyncIterator[str]:
        try:
            async for chunk in self._model.astream(messages):
                usage = getattr(chunk, "usage_metadata", None)
                if usage and usage_out is not None:
                    usage_out["input_tokens"] = usage.get("input_tokens")
                    usage_out["output_tokens"] = usage.get("output_tokens")
                text = _chunk_text(chunk.content)
                if text:
                    yield text
        except (APITimeoutError, httpx.TimeoutException) as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except APIStatusError as exc:
            raise AI_UPSTREAM_ERROR from exc
        except Exception as exc:
            raise AI_UPSTREAM_ERROR from exc

    async def acomplete(self, messages: list[BaseMessage]) -> str:
        try:
            result = await self._model.ainvoke(messages)
        except (APITimeoutError, httpx.TimeoutException) as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except APIStatusError as exc:
            raise AI_UPSTREAM_ERROR from exc
        except Exception as exc:
            raise AI_UPSTREAM_ERROR from exc
        return _chunk_text(result.content).strip()

    async def aclose(self) -> None:
        client = getattr(self._model, "root_async_client", None) or getattr(
            self._model, "async_client", None
        )
        close = getattr(client, "close", None)
        if close is not None:
            await close()


def _chunk_text(content: Any) -> str:
    if isinstance(content, str):
        return content
    if not isinstance(content, list):
        return ""
    parts: list[str] = []
    for block in content:
        if isinstance(block, str):
            parts.append(block)
            continue
        if isinstance(block, dict) and block.get("type") in {"text", "text_delta"}:
            text = block.get("text")
            if isinstance(text, str):
                parts.append(text)
    return "".join(parts)