from __future__ import annotations

from typing import Any

import httpx

from app.config import Settings
from app.errors import (
    AI_IMAGE_INVALID,
    AI_INDEX_FAILED,
    AI_RETRIEVAL_FAILED,
    AI_STICKER_RENDER_FAILED,
    AI_UPSTREAM_ERROR,
    AI_UPSTREAM_TIMEOUT,
)
from app.privacy import internal_headers


class GoInternalClient:
    def __init__(
        self,
        settings: Settings,
        transport: httpx.AsyncBaseTransport | None = None,
    ) -> None:
        self._client = httpx.AsyncClient(
            base_url=settings.go_internal_base_url.rstrip("/"),
            headers={"X-Internal-Key": settings.internal_secret},
            timeout=settings.go_internal_timeout_seconds,
            transport=transport,
            event_hooks={"request": [internal_headers]},
        )

    async def check_consent(self, token: str, purposes: str) -> bool:
        response = await self._client.get(
            "/internal/v1/privacy/check",
            headers={"X-Privacy": token, "X-Privacy-Need": purposes},
        )
        return response.status_code == 200 and response.json().get("data") is True

    async def get_ai_context(self, user_id: int, request_id: str) -> dict[str, Any] | None:
        try:
            response = await self._client.get(
                f"/internal/v1/users/{user_id}/ai-context",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code == 404:
            return None
        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR

        body = response.json()
        if body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        return data if isinstance(data, dict) else None

    async def search_published_equipment(
        self,
        query: str,
        limit: int,
        request_id: str,
        *,
        muscle: str | None = None,
        category_id: int | None = None,
        page: int = 1,
    ) -> list[dict[str, Any]]:
        params: dict[str, str | int] = {"query": query, "limit": limit, "page": page}
        if muscle:
            params["muscle"] = muscle
        if category_id is not None:
            params["category_id"] = category_id
        return await self._catalog_items("equipment", params, request_id)

    async def search_published_exercises(self, query: str, request_id: str) -> list[dict[str, Any]]:
        return await self._catalog_items("exercises", {"query": query}, request_id)

    async def _catalog_items(
        self, resource: str, params: dict[str, str | int], request_id: str
    ) -> list[dict[str, Any]]:
        try:
            response = await self._client.get(
                f"/internal/v1/{resource}/published",
                params=params,
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR
        body = response.json()
        if body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        if not isinstance(data, dict):
            raise AI_UPSTREAM_ERROR
        items = data.get("items")
        return items if isinstance(items, list) else []

    async def get_published_equipment(
        self,
        equipment_id: int,
        request_id: str,
    ) -> dict[str, Any] | None:
        try:
            response = await self._client.get(
                f"/internal/v1/equipment/published/{equipment_id}",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code == 404:
            return None
        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR
        body = response.json()
        if body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        return data if isinstance(data, dict) else None

    async def memory_items(self, user_id: int, rid: str, mode: str, refs: list[dict]) -> list[dict]:
        try:
            response = await self._client.post(
                f"/internal/v1/users/{user_id}/memories",
                headers={"X-Request-ID": rid},
                json={"mode": mode, "refs": refs},
            )
            response.raise_for_status()
            body = response.json()
            if body["code"] != 0 or not isinstance(body["data"]["items"], list):
                raise AI_RETRIEVAL_FAILED
            return body["data"]["items"]
        except (httpx.HTTPError, ValueError, KeyError, TypeError) as exc:
            raise AI_RETRIEVAL_FAILED from exc

    async def get_chat_facts(self, uid: int, rid: str, params: dict) -> dict:
        try:
            response = await self._client.get(
                f"/internal/v1/users/{uid}/chat-facts",
                params=params,
                headers={"X-Request-ID": rid},
            )
            response.raise_for_status()
            body = response.json()
            data = body["data"]
            if body["code"] or any(data[k] != params[k] for k in ("from", "to")):
                raise AI_UPSTREAM_ERROR
            return data
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except (httpx.HTTPError, ValueError, KeyError, TypeError) as exc:
            raise AI_UPSTREAM_ERROR from exc

    async def get_daily_state(
        self, user_id: int, request_id: str, date: str | None = None
    ) -> dict[str, Any]:
        """Read the compact fact card without injecting it into chat or plans."""
        try:
            response = await self._client.get(
                f"/internal/v1/users/{user_id}/daily-state",
                params={"date": date} if date else {},
                headers={"X-Request-ID": request_id},
            )
            response.raise_for_status()
            body = response.json()
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except (httpx.HTTPError, ValueError) as exc:
            raise AI_UPSTREAM_ERROR from exc

        if not isinstance(body, dict) or body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        if not isinstance(data, dict) or not all(
            isinstance(data.get(key), dict) for key in ("decision", "day", "recent", "previous")
        ):
            raise AI_UPSTREAM_ERROR
        if data["decision"].get("state") not in ("insufficient", "pause", "adjust", "as_planned"):
            raise AI_UPSTREAM_ERROR
        return data

    async def get_training_summary(
        self,
        user_id: int,
        request_id: str,
    ) -> dict[str, Any]:
        try:
            response = await self._client.get(
                f"/internal/v1/users/{user_id}/training-summary",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR
        body = response.json()
        if body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        return data if isinstance(data, dict) else {}

    async def get_knowledge_file(self, file_id: int, request_id: str) -> bytes:
        try:
            response = await self._client.get(
                f"/internal/v1/knowledge/files/{file_id}",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code == 404:
            raise AI_INDEX_FAILED
        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR
        return response.content

    async def get_image_file(self, file_id: int, request_id: str) -> bytes:
        try:
            response = await self._client.get(
                f"/internal/v1/images/{file_id}/content",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_STICKER_RENDER_FAILED from exc

        if response.status_code == 404:
            raise AI_IMAGE_INVALID
        if response.status_code != 200:
            raise AI_STICKER_RENDER_FAILED
        if not response.content:
            raise AI_IMAGE_INVALID
        return response.content

    async def get_checkin_summary(
        self,
        user_id: int,
        days: int,
        request_id: str,
    ) -> dict[str, Any]:
        try:
            response = await self._client.get(
                f"/internal/v1/users/{user_id}/checkin-summary",
                params={"days": days},
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_UPSTREAM_TIMEOUT from exc
        except httpx.HTTPError as exc:
            raise AI_UPSTREAM_ERROR from exc

        if response.status_code != 200:
            raise AI_UPSTREAM_ERROR
        body = response.json()
        if body.get("code") != 0:
            raise AI_UPSTREAM_ERROR
        data = body.get("data")
        return data if isinstance(data, dict) else {}

    async def get_knowledge_state(self, request_id: str) -> dict[str, Any]:
        try:
            response = await self._client.get(
                "/internal/v1/knowledge/state",
                headers={"X-Request-ID": request_id},
            )
        except httpx.TimeoutException as exc:
            raise AI_RETRIEVAL_FAILED from exc
        except httpx.HTTPError as exc:
            raise AI_RETRIEVAL_FAILED from exc

        if response.status_code != 200:
            raise AI_RETRIEVAL_FAILED
        body = response.json()
        if body.get("code") != 0 or not isinstance(body.get("data"), dict):
            raise AI_RETRIEVAL_FAILED
        return body["data"]

    async def aclose(self) -> None:
        await self._client.aclose()
