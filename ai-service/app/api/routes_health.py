from __future__ import annotations

import asyncio

from fastapi import APIRouter, Request

from app.api.envelope import envelope
from app.errors import SYSTEM_NOT_READY

router = APIRouter()


@router.get("/healthz")
async def healthz(request: Request) -> dict:
    return envelope(request, data={"status": "ok"})


@router.get("/readyz")
async def readyz(request: Request) -> dict:
    if getattr(request.app.state, "draining", False):
        raise SYSTEM_NOT_READY
    store = request.app.state.knowledge_store
    if store is None:
        raise SYSTEM_NOT_READY
    ok, _ = await asyncio.to_thread(store.health)
    if not ok:
        raise SYSTEM_NOT_READY
    cache_status = "ok"
    cache = getattr(request.app.state, "redis_cache", None)
    if cache is not None:
        try:
            await cache.ping()
        except Exception:
            cache_status = "degraded"
    return envelope(
        request,
        data={
            "status": "ok",
            "embedding": "ok",
            "postgres": "ok",
            "redis_cache": cache_status,
            "table": store.table,
        },
    )