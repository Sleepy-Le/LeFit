import asyncio
import os
from datetime import date
from pathlib import Path
from types import SimpleNamespace
from uuid import uuid4

import psycopg
import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from redis.asyncio import Redis

from app.api.routes_memory import Purge, purge, router
from app.errors import AUTH_FORBIDDEN
from app.retrieval.cache import RedisJSONCache
from app.retrieval.memory import Job, MemoryStore, Snippet


def test_purge_requires_internal_key():
    app = FastAPI()
    app.include_router(router)
    app.state.settings = SimpleNamespace(internal_secret="fixture")
    with pytest.raises(type(AUTH_FORBIDDEN)):
        TestClient(app).post("/internal/v1/memories/purge", json={"user_id": 1, "threads": []})


@pytest.mark.skipif(os.getenv("LEFIT_PHASE24_PRIVATE") != "1", reason="dedicated loopback only")
@pytest.mark.asyncio
async def test_delayed_projection_and_redis():
    dsn = "postgresql://postgres@127.0.0.1:34966/postgres?sslmode=disable"
    url = "redis://127.0.0.1:34965/"
    store = MemoryStore(SimpleNamespace(connection=lambda: psycopg.connect(dsn)))
    a, b = uuid4(), uuid4()
    uid = a.int % (1 << 50) + 1
    vector = [0.01] * 1024
    item = Snippet(
        id=1,
        version=1,
        consent=1,
        source="preference",
        source_id="1",
        date_from=date.today(),
        date_to=date.today(),
        content="fixture",
    )
    job = Job(user_id=uid, id=1, consent=1, version=1, remove=False)
    store.write(job, item, vector)
    store.write(job.model_copy(update={"user_id": uid + 1}), item, vector)

    with psycopg.connect(dsn) as con:
        schema = await asyncio.to_thread(
            Path("migrations/0001_kb_chunks_v1.up.sql").read_text, encoding="utf-8"
        )
        con.execute(
            schema.format(
                table="kb_chunks_v1",
                dense_index="lab_dense",
                tsv_index="lab_tsv",
                doc_index="lab_doc",
            )
        )
        con.execute(
            "INSERT INTO kb_chunks_v1(chunk_id,doc_id,doc_version,section_path,chunk_index,"
            "source_name,published_at,text,text_seg,tsv,dense) VALUES "
            "(%s,'public',1,'public',0,'fixture',0,'sample','sample',"
            "to_tsvector('simple','sample'),%s::vector)",
            (str(a), str(vector)),
        )

    def counts():
        with psycopg.connect(dsn) as con:
            assert (
                con.execute(
                    "SELECT count(*) FROM kb_chunks_v1 WHERE chunk_id=%s AND dense IS NOT NULL",
                    (str(a),),
                ).fetchone()[0]
                == 1
            )
            return [
                con.execute(
                    "SELECT count(*) FROM personal_memory_v1 "
                    "WHERE user_id=%s AND dense IS NOT NULL",
                    (i,),
                ).fetchone()[0]
                for i in (uid, uid + 1)
            ]

    assert counts() == [1, 1]
    async with Redis.from_url(url + "0") as db, Redis.from_url(url + "2") as cache:
        keys = [
            f"{p}:{a}:fixture"
            for p in ("checkpoint", "checkpoint_write", "checkpoint_latest", "write_keys_zset")
        ]
        keep = f"checkpoint:{b}:fixture"
        for key in [*keys, keep]:
            await db.set(key, "1", ex=300)
        await cache.set(keep, "public", ex=300)
        state = SimpleNamespace(
            settings=SimpleNamespace(redis_url=url + "0", checkpointer_backend="redis"),
            memory_tool=SimpleNamespace(store=store),
            redis_cache=RedisJSONCache(url + "2", cache),
        )
        request = SimpleNamespace(app=SimpleNamespace(state=state), state=SimpleNamespace())
        assert await db.exists(*keys) == 4
        for _ in range(2):
            result = await purge(Purge(user_id=uid, threads=[a]), request)
            assert result["data"]["verified"]
            store.write(job.model_copy(update={"version": 8}), item, vector)
            assert counts() == [0, 1]
            assert await db.exists(*keys) == 0
            assert await db.exists(keep) and await cache.exists(keep)
