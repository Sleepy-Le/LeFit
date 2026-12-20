from __future__ import annotations

import httpx
import pytest

from app.clients.go_internal import GoInternalClient
from app.config import Settings
from app.errors import AppError


def make_settings() -> Settings:
    return Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        checkpointer_backend="memory",
    )


@pytest.mark.asyncio
async def test_daily_state_contract() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/internal/v1/users/7/daily-state"
        assert request.headers["X-Internal-Key"] == "x" * 32
        assert request.headers["X-Request-ID"] == "req-7"
        assert request.url.params["date"] == "2026-12-01"
        data = {
            "day": {"completion_pct": None},
            "recent": {},
            "previous": {},
            "decision": {"state": "insufficient"},
        }
        return httpx.Response(200, json={"code": 0, "data": data})

    client = GoInternalClient(make_settings(), transport=httpx.MockTransport(handler))
    try:
        data = await client.get_daily_state(7, "req-7", "2026-12-01")
        assert data["day"]["completion_pct"] is None
    finally:
        await client.aclose()


@pytest.mark.asyncio
@pytest.mark.parametrize("status", [403, 200])
async def test_daily_state_rejects_denied_or_incomplete(status: int) -> None:
    client = GoInternalClient(
        make_settings(),
        transport=httpx.MockTransport(lambda _: httpx.Response(status, json={"code": 0})),
    )
    try:
        with pytest.raises(AppError):
            await client.get_daily_state(7, "req-7")
    finally:
        await client.aclose()


@pytest.mark.asyncio
async def test_get_ai_context_sends_internal_headers() -> None:
    def handler(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/internal/v1/users/7/ai-context"
        assert request.headers["X-Internal-Key"] == "x" * 32
        assert request.headers["X-Request-ID"] == "req-7"
        return httpx.Response(
            200,
            json={
                "code": 0,
                "error_key": "",
                "message": "",
                "data": {"user_id": 7, "profile_completed": True},
                "request_id": "req-7",
            },
        )

    client = GoInternalClient(make_settings(), transport=httpx.MockTransport(handler))
    try:
        data = await client.get_ai_context(7, "req-7")
    finally:
        await client.aclose()

    assert data == {"user_id": 7, "profile_completed": True}


@pytest.mark.asyncio
async def test_get_ai_context_accepts_missing_profile() -> None:
    client = GoInternalClient(
        make_settings(),
        transport=httpx.MockTransport(lambda _: httpx.Response(404)),
    )
    try:
        data = await client.get_ai_context(7, "req-7")
    finally:
        await client.aclose()

    assert data is None


@pytest.mark.asyncio
async def test_get_ai_context_maps_server_error() -> None:
    client = GoInternalClient(
        make_settings(),
        transport=httpx.MockTransport(lambda _: httpx.Response(500, json={"code": 4001})),
    )
    try:
        with pytest.raises(AppError) as raised:
            await client.get_ai_context(7, "req-7")
    finally:
        await client.aclose()

    assert raised.value.code == 3003
    assert raised.value.error_key == "AI_UPSTREAM_ERROR"
