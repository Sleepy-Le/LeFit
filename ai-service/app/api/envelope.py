from __future__ import annotations

from typing import Any

from fastapi import Request


def request_id(request: Request) -> str:
    return getattr(request.state, "request_id", "")


def envelope(
    request: Request,
    *,
    code: int = 0,
    error_key: str = "",
    message: str = "",
    data: Any = None,
) -> dict[str, Any]:
    return {
        "code": code,
        "error_key": error_key,
        "message": message,
        "data": data,
        "request_id": request_id(request),
    }