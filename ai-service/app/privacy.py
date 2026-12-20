"""A request-local fence, rechecked at the transport boundary (including retries)."""

from contextvars import ContextVar
from dataclasses import dataclass
from typing import Any

import httpx
from fastapi import Request

from app.errors import AUTH_FORBIDDEN


@dataclass(frozen=True)
class Scope:
    client: Any
    token: str
    purposes: str
    use: str

    async def check(self) -> None:
        try:
            ok = await self.client.check_consent(self.token, self.purposes)
        except Exception:
            raise AUTH_FORBIDDEN from None
        if not ok:
            raise AUTH_FORBIDDEN


scope: ContextVar[Scope | None] = ContextVar("scope", default=None)


async def authorize(request: Request) -> None:
    body = await request.json()
    if not isinstance(body, dict):
        raise AUTH_FORBIDDEN
    use = request.url.path.rsplit("/", 1)[-1]
    if use == "sync" and body.get("remove") is True:
        # Tombstones contain identifiers only. No embedding is computed.
        return
    token = request.headers.get("X-Privacy", "")
    owner, _, revision = token.partition(".")
    if not owner.isdecimal() or not revision.isdecimal():
        raise AUTH_FORBIDDEN
    if use != "polish" and str(body.get("user_id")) != owner:
        raise AUTH_FORBIDDEN
    purposes = {
        "sync": "health,ai,memory",
        "sticker": "photo",
        "recognize": "photo,vision",
        "polish": "ai",
    }.get(use, "health,ai")
    if use == "stream" and body.get("image_file_id"):
        purposes += ",photo,vision"
    bound = Scope(request.app.state.go_client, token, purposes, use)
    await bound.check()
    scope.set(bound)


async def provider_check(_: httpx.Request) -> None:
    bound = scope.get()
    if bound is not None:
        await bound.check()


async def internal_headers(request: httpx.Request) -> None:
    bound = scope.get()
    if bound is not None:
        request.headers["X-Privacy"] = bound.token
        request.headers["X-Privacy-Use"] = bound.use


def profile_fields(raw: dict) -> dict:
    keys = {
        "experience_level",
        "goal",
        "weekly_training_days",
        "session_duration_min",
        "injury_status",
        "profile_completed",
    }
    return {k: v for k, v in raw.items() if k in keys and isinstance(v, (str, int, bool))}


def training_fields(raw: dict) -> dict:
    out = {k: raw[k] for k in ("available", "window_days") if k in raw}
    for group, fields in {
        "actual_training": (
            "planned_sets",
            "effective_sets",
            "skipped_sets",
            "elapsed_seconds",
            "volume_kg",
            "available",
            "sessions",
            "total_sets",
        ),
        "adopted_plans": ("count", "planned_sessions", "planned_sets"),
    }.items():
        if isinstance(data := raw.get(group), dict):
            out[group] = {
                k: v
                for k, v in data.items()
                if k in fields and isinstance(v, (int, float, type(None)))
            }
    return out
