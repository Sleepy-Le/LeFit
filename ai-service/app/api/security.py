from __future__ import annotations

import hmac

from fastapi import Header, Request

from app.errors import AUTH_FORBIDDEN


async def verify_internal_key(
    request: Request,
    x_internal_key: str | None = Header(default=None, alias="X-Internal-Key"),
) -> None:
    settings = request.app.state.settings
    if not x_internal_key or not hmac.compare_digest(x_internal_key, settings.internal_secret):
        raise AUTH_FORBIDDEN