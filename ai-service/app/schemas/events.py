from __future__ import annotations

import json
from typing import Any

ALLOWED_EVENTS = {"meta", "progress", "delta", "sources", "result", "done", "error"}


def sse_event(name: str, data: dict[str, Any]) -> str:
    if name not in ALLOWED_EVENTS:
        raise ValueError(f"unsupported SSE event: {name}")
    payload = json.dumps(data, ensure_ascii=False, separators=(",", ":"), default=str)
    if "\n" in payload or "\r" in payload:
        raise ValueError("SSE event payload must be a single line")
    return f"event: {name}\ndata: {payload}\n\n"