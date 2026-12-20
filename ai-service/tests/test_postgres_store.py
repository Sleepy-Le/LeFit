from __future__ import annotations

import os
from pathlib import Path

import psycopg
import pytest

from app.clients.postgres import PostgresKnowledgeStore
from app.config import Settings

pytestmark = pytest.mark.skipif(
    os.getenv("RUN_REAL_PG_TESTS") != "1",
    reason="set RUN_REAL_PG_TESTS=1 to run PostgreSQL integration tests",
)

SCHEMA = Path(__file__).resolve().parents[1] / "migrations" / "0001_kb_chunks_v1.up.sql"
TABLE = "kb_chunks_test_v1"


def make_settings() -> Settings:
    return Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        embedding_api_key="test-embedding-key",
        pg_dsn=os.environ["LEFIT_PG_DSN"],
        kb_table_version="test_v1",
    )


def reset_table(dsn: str) -> None:
    sql = SCHEMA.read_text(encoding="utf-8").format(
        table=TABLE,
        dense_index=f"{TABLE}_dense_hnsw",
        tsv_index=f"{TABLE}_tsv_gin",
        doc_index=f"{TABLE}_doc_version",
    )
    with psycopg.connect(dsn, autocommit=True) as connection:
        connection.execute(f"DROP TABLE IF EXISTS {TABLE}")
        connection.execute(sql)


def vector(value: float) -> list[float]:
    return [value] * 1024


def row(chunk_id: str = "doc-1:1:0", text: str = "膝盖内扣是常见错误") -> dict:
    return {
        "chunk_id": chunk_id,
        "doc_id": "doc-1",
        "doc_version": 1,
        "section_path": "深蹲/常见错误",
        "chunk_index": 0,
        "source_name": "squat.md",
        "published_at": 1700000000,
        "tags": "腿部",
        "text": text,
        "dense": vector(0.1),
    }


def test_schema_and_indexes() -> None:
    dsn = os.environ["LEFIT_PG_DSN"]
    reset_table(dsn)
    store = PostgresKnowledgeStore(make_settings())
    try:
        ok, detail = store.health()
        assert ok, detail
        with psycopg.connect(dsn) as connection:
            column = connection.execute(
                "SELECT format_type(atttypid, atttypmod) FROM pg_attribute "
                "WHERE attrelid = %s::regclass AND attname = 'dense'",
                (TABLE,),
            ).fetchone()
            assert column == ("vector(1024)",)
            indexes = connection.execute(
                "SELECT indexdef FROM pg_indexes WHERE tablename = %s",
                (TABLE,),
            ).fetchall()
            joined = " ".join(item[0] for item in indexes).lower().replace("'", "")
            assert "using hnsw" in joined
            assert "using gin" in joined
            assert "m=16" in joined.replace(" ", "")
            assert "ef_construction=200" in joined.replace(" ", "")
    finally:
        store.aclose()


def test_512_dimension_vector_is_rejected() -> None:
    dsn = os.environ["LEFIT_PG_DSN"]
    reset_table(dsn)
    try:
        with psycopg.connect(dsn, autocommit=True) as connection:
            from pgvector.psycopg import register_vector

            register_vector(connection)
            with pytest.raises(psycopg.Error):
                connection.execute(
                    f"""
                    INSERT INTO {TABLE} (
                        chunk_id, doc_id, doc_version, section_path, chunk_index,
                        source_name, published_at, tags, text, text_seg, tsv, dense
                    ) VALUES (
                        'bad', 'doc-1', 1, 's', 0, 's.md', 1700000000, '',
                        '原文', '原文', to_tsvector('simple', '原文'), %s
                    )
                    """,
                    (vector(0.1)[:512],),
                )
    finally:
        with psycopg.connect(dsn, autocommit=True) as connection:
            connection.execute(f"DROP TABLE IF EXISTS {TABLE}")


def test_text_is_original_and_text_seg_is_jieba() -> None:
    dsn = os.environ["LEFIT_PG_DSN"]
    reset_table(dsn)
    store = PostgresKnowledgeStore(make_settings())
    try:
        original = "膝盖内扣是常见错误，应保持膝盖与脚尖方向一致。"
        store.replace_version("doc-1", 1, [row(text=original)])
        with psycopg.connect(dsn) as connection:
            text, text_seg, tsv = connection.execute(
                f"SELECT text, text_seg, tsv::text FROM {TABLE} WHERE chunk_id = 'doc-1:1:0'"
            ).fetchone()
        assert text == original
        assert " " in text_seg
        assert "膝盖" in text_seg
        assert "膝盖内扣是常见错误" in tsv or "膝盖" in tsv

        dense = store.search_dense(vector(0.1), 5)
        fulltext = store.search_fulltext("膝盖内扣", 5)
        assert dense[0]["text"] == original
        assert fulltext[0]["text"] == original

        from app.retrieval.citations import build_sources
        from app.retrieval.search import RetrievedChunk

        source = build_sources(
            [
                RetrievedChunk(
                    chunk_id=dense[0]["chunk_id"],
                    doc_id=dense[0]["doc_id"],
                    doc_version=dense[0]["doc_version"],
                    title="深蹲指南",
                    section_path=dense[0]["section_path"],
                    source_name=dense[0]["source_name"],
                    text=dense[0]["text"],
                    score=0.0,
                    dense_score=dense[0]["dense_score"],
                    text_score=None,
                )
            ]
        )[0]
        assert source["snippet"] == original[:200]
        assert " " not in source["snippet"]
    finally:
        store.aclose()
        with psycopg.connect(dsn, autocommit=True) as connection:
            connection.execute(f"DROP TABLE IF EXISTS {TABLE}")


def test_dense_and_fulltext_search() -> None:
    dsn = os.environ["LEFIT_PG_DSN"]
    reset_table(dsn)
    store = PostgresKnowledgeStore(make_settings())
    try:
        store.replace_version("doc-1", 1, [row()])
        dense = store.search_dense(vector(0.1), 5)
        assert dense and dense[0]["chunk_id"] == "doc-1:1:0"
        assert dense[0]["dense_score"] > 0.99
        fulltext = store.search_fulltext("膝盖内扣", 5)
        assert fulltext and fulltext[0]["chunk_id"] == "doc-1:1:0"
        assert fulltext[0]["text_score"] > 0
    finally:
        store.aclose()
        with psycopg.connect(dsn, autocommit=True) as connection:
            connection.execute(f"DROP TABLE IF EXISTS {TABLE}")