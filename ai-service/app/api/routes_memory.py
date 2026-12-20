import asyncio
from uuid import UUID

from fastapi import APIRouter, Depends, Request
from pydantic import BaseModel, Field, PositiveInt
from redis.asyncio import Redis

from app.api.envelope import envelope, request_id
from app.api.security import verify_internal_key
from app.errors import AI_INDEX_FAILED
from app.privacy import authorize
from app.retrieval.memory import Job

router = APIRouter(prefix="/internal/v1/memories", dependencies=[Depends(verify_internal_key)])


@router.post("/sync", dependencies=[Depends(authorize)])
async def sync(job: Job, request: Request):
    try:
        await request.app.state.memory_tool.sync(job, request_id(request))
    except Exception:
        raise AI_INDEX_FAILED from None
    return envelope(request, data={"applied": True})


class Purge(BaseModel, extra="forbid"):
    user_id: PositiveInt
    threads: list[UUID] = Field(max_length=50)


@router.post("/purge")
async def purge(job: Purge, request: Request):
    state = request.app.state
    try:
        await asyncio.to_thread(state.memory_tool.store.purge, job.user_id)
        if state.settings.checkpointer_backend == "redis":
            async with Redis.from_url(state.settings.redis_url) as db:
                await db.ping()
                await purge_threads(db, job.threads)
        else:
            for thread in job.threads:
                await state.checkpointer.adelete_thread(str(thread))
                config = {"configurable": {"thread_id": str(thread)}}
                async for _ in state.checkpointer.alist(config, limit=1):
                    raise ValueError("checkpoint remains")
        # DB2 has only public/cross-request hashes. Never delete by guessing.
        await state.redis_cache.ping()
    except Exception:
        raise AI_INDEX_FAILED from None
    return envelope(request, data={"verified": True})


async def purge_threads(db: Redis, threads: list[UUID]) -> None:
    # LangGraph also has latest pointers, orphan writes and write-key registries
    # that may not appear in the checkpoint index. UUIDs are validated upstream.
    for thread in threads:
        for prefix in (
            "checkpoint",
            "checkpoint_latest",
            "checkpoint_write",
            "write_keys_zset",
            "checkpoint_blob",
        ):
            pattern = f"{prefix}:{thread}:*"
            async for key in db.scan_iter(match=pattern, count=200):
                await db.delete(key)
            async for _ in db.scan_iter(match=pattern, count=200):
                raise ValueError("checkpoint key remains")
