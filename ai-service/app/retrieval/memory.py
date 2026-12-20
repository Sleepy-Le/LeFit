"""Private retrieval. Go issues current revisions and supplies the final snippets."""

import asyncio
import math
import re
from datetime import date
from typing import Literal

import jieba
from pydantic import BaseModel, ConfigDict, Field, PositiveInt

from app.clients.embeddings import EmbeddingClient
from app.clients.go_internal import GoInternalClient
from app.clients.postgres import PostgresKnowledgeStore
from app.safety import review

Source = Literal["day", "week", "preference", "feedback"]


class Revision(BaseModel, frozen=True):
    id: PositiveInt
    consent: PositiveInt
    version: PositiveInt


class Job(Revision):
    model_config = ConfigDict(extra="forbid")
    user_id: PositiveInt
    remove: bool


class Snippet(Revision):
    source: Source
    source_id: str = Field(min_length=1, max_length=36)
    date_from: date
    date_to: date
    content: str = Field(min_length=1, max_length=500)


class Query(BaseModel):
    model_config = ConfigDict(extra="forbid", str_strip_whitespace=True)
    topic: str = Field(min_length=1, max_length=80)
    start: date | None = None
    end: date | None = None
    source: Source | None = None
    limit: int = Field(default=3, ge=1, le=5)


def revision(item: Revision) -> Revision:
    return Revision(**item.model_dump(include={"id", "version", "consent"}))


def terms(text: str) -> list[str]:
    return [t for t in jieba.cut_for_search(text) if re.fullmatch(r"\w+", t) and len(t) > 1]


class MemoryStore:
    def __init__(self, pg: PostgresKnowledgeStore):
        self.pg = pg

    def purge(self, uid: int) -> None:
        # id=0 cannot be issued by MySQL or Job. Serialize with every upsert,
        # including a first write in flight when Go deleted the owner.
        with self.pg.connection() as con:
            con.execute("SELECT set_config('lefit.owner', %s, true)", (str(uid),))
            con.execute("SELECT pg_advisory_xact_lock(%s::bigint)", (uid,))
            con.execute(
                "INSERT INTO personal_memory_v1(user_id,id,consent,version) "
                "VALUES (%s,0,0,0) ON CONFLICT DO NOTHING",
                (uid,),
            )
            con.execute("DELETE FROM personal_memory_v1 WHERE user_id=%s AND id<>0", (uid,))
            if con.execute(
                "SELECT 1 FROM personal_memory_v1 WHERE user_id=%s AND "
                "(id<>0 OR dense IS NOT NULL OR tsv IS NOT NULL)",
                (uid,),
            ).fetchone():
                raise ValueError("private projection remains")

    def write(self, job: Job, item: Snippet | None, vector: list[float] | None):
        # A null projection is a high-water mark. A delayed write can never
        # replace it or overwrite a newer authorization.
        with self.pg.connection() as con:
            con.execute("SELECT set_config('lefit.owner', %s, true)", (str(job.user_id),))
            con.execute("SELECT pg_advisory_xact_lock(%s::bigint)", (job.user_id,))
            if con.execute(
                "SELECT 1 FROM personal_memory_v1 WHERE user_id=%s AND id=0", (job.user_id,)
            ).fetchone():
                return
            con.execute(
                """
                INSERT INTO personal_memory_v1 AS m
                (user_id,id,consent,version,source,date_from,date_to,tsv,dense)
                VALUES (%s,%s,%s,%s,%s,%s,%s,to_tsvector('simple',%s),%s::vector)
                ON CONFLICT (user_id,id) DO UPDATE SET
                   consent=excluded.consent,version=excluded.version,
                   source=excluded.source,date_from=excluded.date_from,date_to=excluded.date_to,
                   tsv=excluded.tsv,dense=excluded.dense
                WHERE (m.consent,m.version)<(excluded.consent,excluded.version)
                   OR ((m.consent,m.version)=(excluded.consent,excluded.version)
                       AND excluded.dense IS NULL AND m.dense IS NOT NULL)
                """,
                (
                    job.user_id,
                    job.id,
                    job.consent,
                    job.version,
                    item.source if item else None,
                    item.date_from if item else None,
                    item.date_to if item else None,
                    " ".join(terms(item.content)) if item else None,
                    vector,
                ),
            )

    def rank(
        self, uid: int, refs: list[Revision], q: Query, vector: list[float] | None
    ) -> list[Revision]:
        # Exact cosine over <=200 authorized rows. No global ANN candidate pool.
        text = " | ".join(dict.fromkeys(terms(q.topic))) or "lefitnomatch"
        with self.pg.connection() as con:
            con.execute("SELECT set_config('lefit.owner', %s, true)", (str(uid),))
            rows = con.execute(
                """
                WITH allowed AS MATERIALIZED (
                  SELECT m.id,m.consent,m.version,m.tsv,m.dense,m.date_to
                  FROM personal_memory_v1 m
                  JOIN unnest(%s::bigint[],%s::bigint[],%s::bigint[]) a(id,consent,version)
                  USING(id,consent,version)
                  WHERE m.user_id=%s AND m.dense IS NOT NULL
                    AND m.source=coalesce(%s::text,m.source)
                    AND m.date_from>=coalesce(%s::date,m.date_from)
                    AND m.date_to<=coalesce(%s::date,m.date_to)
                ), scores AS (
                  SELECT *,ts_rank_cd(tsv,to_tsquery('simple',%s)) ft,
                    1-(dense <=> %s::vector) sim FROM allowed
                ), ranks AS (
                  SELECT *,row_number() OVER (ORDER BY ft DESC,date_to DESC,id DESC) fr,
                    row_number() OVER (ORDER BY sim DESC,date_to DESC,id DESC) dr
                  FROM scores WHERE ft>0 OR sim>=0.35
                )
                SELECT id,consent,version FROM ranks
                ORDER BY (CASE WHEN ft>0 THEN 1.0/(60+fr) ELSE 0 END +
                          CASE WHEN sim>=0.35 THEN 1.0/(60+dr) ELSE 0 END) DESC,
                          date_to DESC,id DESC LIMIT %s
                """,
                (
                    [r.id for r in refs],
                    [r.consent for r in refs],
                    [r.version for r in refs],
                    uid,
                    q.source,
                    q.start,
                    q.end,
                    text,
                    vector,
                    q.limit,
                ),
            ).fetchall()
        return [Revision(id=i, consent=c, version=v) for i, c, v in rows]


class MemoryTool:
    def __init__(self, go: GoInternalClient, store: MemoryStore, embeddings: EmbeddingClient):
        self.go, self.store, self.embeddings = go, store, embeddings

    async def _vector(self, text: str):
        async with asyncio.timeout(8):
            review(text)
            (vector,) = await self.embeddings.embed([text])
        if len(vector) != 1024 or not all(map(math.isfinite, vector)) or not any(vector):
            raise ValueError("invalid private embedding")
        return vector

    async def sync(self, job: Job, rid: str):
        if job.remove:
            await asyncio.to_thread(self.store.write, job, None, None)
            return
        key = revision(job)

        async def current():
            items = await self.go.memory_items(job.user_id, rid, "index", [key.model_dump()])
            if not items:
                return None
            (item,) = items
            snippet = Snippet.model_validate(item)
            if revision(snippet) != key:
                raise ValueError("invalid memory revision")
            return snippet

        item = await current()
        if item is None:
            raise ValueError("expired job")
        # Erase superseded data even if embedding subsequently fails. Keep
        # the previous revision as a barrier against out-of-order delivery.
        if job.version > 1:
            barrier = job.model_copy(update={"remove": True, "version": job.version - 1})
            await asyncio.to_thread(self.store.write, barrier, None, None)
        vector = await self._vector(item.content)
        if await current() != item:
            raise ValueError("expired job")
        await asyncio.to_thread(self.store.write, job, item, vector)

    async def search(self, uid: int, rid: str, q: Query) -> tuple[list[Snippet], bool]:
        if q.start and q.end and q.start > q.end:
            raise ValueError("invalid date range")
        manifest = await self.go.memory_items(uid, rid, "manifest", [])
        if not manifest:
            return [], False
        if len(manifest) > 200:
            raise ValueError("oversized manifest")
        refs = [Revision.model_validate(x) for x in manifest]
        try:
            vector = await self._vector(q.topic)
        except Exception:
            vector = None
        hits = await asyncio.to_thread(self.store.rank, uid, refs, q, vector)
        hits = [h for h in hits if h in refs][: q.limit]
        if not hits:
            return [], vector is None
        items = await self.go.memory_items(uid, rid, "verify", [r.model_dump() for r in hits])
        valid = {}
        for row in items:
            item = Snippet.model_validate(row)
            if (
                q.source
                and q.source != item.source
                or q.start
                and q.start > item.date_from
                or q.end
                and q.end < item.date_to
            ):
                continue
            review(item.content)
            valid[revision(item)] = item
        return [valid[h] for h in hits if h in valid], vector is None
