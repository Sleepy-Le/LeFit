import os
from pathlib import Path

import psycopg
import pytest
from pydantic import ValidationError

from app.agents.recall import personal_answer
from app.clients.postgres import PostgresKnowledgeStore
from app.config import Settings
from app.retrieval.memory import Job, MemoryStore, MemoryTool, Query, revision
from app.retrieval.search import KnowledgeRetriever

SCHEMA = Path(__file__).resolve().parents[1] / "migrations"


class Go:
    def __init__(self):
        self.live = {}
        self.revoked = False
        self.calls = []

    async def get_knowledge_state(self, request_id):
        return {"version": 1, "documents": [{"doc_id": "public", "version": 1}]}

    async def memory_items(self, uid, rid, mode, refs):
        self.calls.append((uid, mode))
        if self.revoked and mode == "verify":
            return []
        if uid not in self.live:
            return []
        item = self.live[uid]
        key = {k: item[k] for k in ("id", "consent", "version")}
        if mode == "manifest":
            return [key]
        return [item] if key in refs else []


class Fixed:
    offline = False

    async def embed(self, texts):
        if self.offline:
            raise TimeoutError()
        return [[1.0] + [0.0] * 1023]


def save(go, uid, text, version=1, consent=1):
    key = dict(id=917001, consent=consent, version=version)
    go.live[uid] = dict(
        **key,
        source="feedback",
        source_id="sample",
        date_from="2026-12-02",
        date_to="2026-12-02",
        content=text,
    )
    return Job(**key, user_id=uid, remove=False)


class Local:
    def __init__(self):
        self.items = {}

    def write(self, job, item, vector):
        self.items[job.user_id] = item

    def rank(self, uid, refs, query, vector):
        return [revision(x) for x in self.items.values() if x]


async def test_do_not_recall_for_plans_or_risks():
    go = Go()
    tool = MemoryTool(go, Local(), Fixed())
    for question in ("我喜欢深蹲，请推荐训练计划", "我的偏好能否作为禁忌", "我最近反馈了多少次"):
        assert await personal_answer(tool, 7, "req", question) is None
    assert go.calls == []


def test_bounds():
    for kwargs in [dict(limit=6), dict(limit=0), dict(user_id=1), dict(source="journal")]:
        with pytest.raises(ValidationError):
            Query(topic="没空", **kwargs)


async def test_stale_and_recheck():
    go, store, client = Go(), Local(), Fixed()
    tool = MemoryTool(go, store, client)
    a = save(go, 41, "没空，加班")
    client.offline = True
    with pytest.raises(TimeoutError):
        await tool.sync(a, "id")
    assert not store.items
    client.offline = False
    await tool.sync(a, "id")
    await tool.sync(a, "id")
    b = save(go, 41, "没空，出差", 2)
    with pytest.raises(ValueError):
        await tool.sync(a, "id")
    await tool.sync(b, "id")
    go.revoked = True
    assert (await tool.search(41, "id", Query(topic="没空")))[0] == []
    go.revoked = False
    del go.live[41]
    await tool.sync(b.model_copy(update={"remove": True, "version": 3}), "id")
    with pytest.raises(ValueError):
        await tool.sync(b, "id")
    assert not store.items[41]
    assert not (await tool.search(41, "id", Query(topic="没空")))[0]


@pytest.mark.skipif(os.getenv("RUN_MEMORY_PG_TESTS") != "1", reason="isolated pgvector required")
async def test_memory_pg():
    dsn = os.environ["LEFIT_PG_DSN"]
    settings = Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test",
        embedding_api_key="test",
        pg_dsn=dsn,
        kb_table_version="memory_public_test",
    )
    pg = PostgresKnowledgeStore(settings)
    schema = SCHEMA
    sql = (
        (schema / "0001_kb_chunks_v1.up.sql")
        .read_text()
        .format(
            table=pg.table,
            dense_index="test_mem_d",
            tsv_index="test_mem_t",
            doc_index="test_mem_doc",
        )
    )
    with psycopg.connect(dsn) as con:
        con.execute(sql)
        con.execute((schema / "0002_personal_memory.up.sql").read_text())
        indexes = con.execute(
            "select indexdef from pg_indexes where tablename='personal_memory_v1'"
        ).fetchall()
        assert len(indexes) >= 3 and "using gin" in str(indexes).lower()
    go, store, client = Go(), MemoryStore(pg), Fixed()
    tool = MemoryTool(go, store, client)
    query = Query(topic="没空")
    from secrets import randbelow

    u = 100000 + randbelow(100000000)
    v = u + 1
    try:
        a = save(go, u, "没空，加班")
        b = save(go, v, "没空，出差")
        await tool.sync(a, "r")
        await tool.sync(b, "r")
        await tool.sync(a, "r")
        public = KnowledgeRetriever(settings, client, pg, go)
        cached = await public.search("没空")
        assert not cached.items
        for uid, word in [(u, "加班"), (v, "出差"), (u, "加班")]:
            assert await public.search("没空") is cached
            hits, down = await tool.search(uid, "r", query)
            assert not down and len(hits) == 1 and word in hits[0].content
        for opts in [dict(start="2026-12-03"), dict(end="2026-11-29"), dict(source="week")]:
            assert not (await tool.search(u, "r", Query(topic="没空", **opts)))[0]
        assert not pg.search_fulltext("没空", 5)
        assert not pg.search_dense([1.0] + [0.0] * 1023, 5)
        client.offline = True
        hits, down = await tool.search(u, "r", query)
        assert down and len(hits) == 1 and "加班" in hits[0].content
        old = hits[0]
        change = save(go, u, "没空，开会", 2)
        assert not (await tool.search(u, "r", query))[0]
        with pytest.raises(TimeoutError):
            await tool.sync(change, "r")
        assert not store.rank(u, [revision(a)], query, None)
        client.offline = False
        await tool.sync(change, "r")
        assert "开会" in (await tool.search(u, "r", query))[0][0].content
        del go.live[u]
        assert not (await tool.search(u, "r", query))[0]
        await tool.sync(change.model_copy(update={"remove": True, "version": 3}), "r")
        store.write(a, old, [1.0] * 1024)
        del go.live[v]
        await tool.sync(b.model_copy(update={"remove": True, "version": 2, "consent": 2}), "r")
        for uid in (u, v):
            with pg.connection() as con:
                con.execute("SELECT set_config('lefit.owner', %s, true)", (str(uid),))
                assert con.execute(
                    "SELECT tsv,dense,source,date_to FROM personal_memory_v1 WHERE user_id=%s",
                    (uid,),
                ).fetchall() == [(None, None, None, None)]
    finally:
        pg.aclose()
