from __future__ import annotations

import logging
import re
from typing import Any

import jieba
from pgvector.psycopg import register_vector
from psycopg.rows import dict_row
from psycopg_pool import ConnectionPool

from app.config import Settings

logger = logging.getLogger(__name__)

TABLE_VERSION = re.compile(r"^[a-z0-9_]{1,32}$")


class PostgresKnowledgeStore:
    def __init__(
        self,
        settings: Settings,
        pool: ConnectionPool | None = None,
    ) -> None:
        version = settings.kb_table_version.strip()
        if not TABLE_VERSION.fullmatch(version):
            raise ValueError(
                "KB_TABLE_VERSION must contain only lowercase letters, digits or underscores"
            )
        self._table = f"kb_chunks_{version}"
        self._dsn = settings.pg_dsn
        self._pool_max = settings.pg_pool_max
        self._pool = pool
        self._owns_pool = pool is None

    @property
    def table(self) -> str:
        return self._table

    def _get_pool(self) -> ConnectionPool:
        if self._pool is None:
            if not self._dsn:
                raise RuntimeError("LEFIT_PG_DSN is required")
            self._pool = ConnectionPool(
                conninfo=self._dsn,
                min_size=0,
                max_size=self._pool_max,
                timeout=5,
                open=True,
                configure=register_vector,
            )
        return self._pool

    def connection(self):
        return self._get_pool().connection()

    def health(self) -> tuple[bool, str]:
        try:
            with self._get_pool().connection() as connection:
                with connection.cursor() as cursor:
                    cursor.execute(
                        "SELECT to_regclass(%s), EXISTS ("
                        "SELECT 1 FROM pg_extension WHERE extname = 'vector')",
                        (self._table,),
                    )
                    row = cursor.fetchone()
                    if row is None or row[0] is None:
                        return False, f"{self._table} is missing"
                    if not row[1]:
                        return False, "pgvector extension is missing"
                    cursor.execute(
                        "SELECT indexdef FROM pg_indexes WHERE tablename = %s",
                        (self._table,),
                    )
                    indexes = " ".join(row[0] or "" for row in cursor.fetchall())
                    if "hnsw" not in indexes.lower():
                        return False, "HNSW index is missing"
                    if "gin" not in indexes.lower():
                        return False, "GIN index is missing"
                    cursor.execute(
                        "SELECT format_type(atttypid, atttypmod) FROM pg_attribute "
                        "WHERE attrelid = %s::regclass AND attname = 'dense'",
                        (self._table,),
                    )
                    dense_type = cursor.fetchone()
                    if dense_type is None or "vector(1024)" not in dense_type[0]:
                        return False, "dense column must be vector(1024)"
        except Exception as exc:
            return False, str(exc)
        return True, ""

    def replace_version(self, doc_id: str, version: int, rows: list[dict[str, Any]]) -> None:
        with self._get_pool().connection() as connection:
            with connection.transaction():
                with connection.cursor() as cursor:
                    cursor.execute(
                        f"DELETE FROM {self._table} WHERE doc_id = %s AND doc_version = %s",
                        (doc_id, version),
                    )
                    for row in rows:
                        text_seg = " ".join(jieba.cut(str(row["text"]), cut_all=False))
                        cursor.execute(
                            f"""
                            INSERT INTO {self._table} (
                                chunk_id, doc_id, doc_version, section_path, chunk_index,
                                source_name, published_at, tags, text, text_seg, tsv, dense
                            ) VALUES (
                                %s, %s, %s, %s, %s, %s, %s, %s, %s, %s,
                                to_tsvector('simple', %s), %s
                            )
                            ON CONFLICT (chunk_id) DO UPDATE SET
                                doc_id = EXCLUDED.doc_id,
                                doc_version = EXCLUDED.doc_version,
                                section_path = EXCLUDED.section_path,
                                chunk_index = EXCLUDED.chunk_index,
                                source_name = EXCLUDED.source_name,
                                published_at = EXCLUDED.published_at,
                                tags = EXCLUDED.tags,
                                text = EXCLUDED.text,
                                text_seg = EXCLUDED.text_seg,
                                tsv = EXCLUDED.tsv,
                                dense = EXCLUDED.dense,
                                created_at = now()
                            """,
                            (
                                row["chunk_id"],
                                row["doc_id"],
                                row["doc_version"],
                                row["section_path"],
                                row["chunk_index"],
                                row["source_name"],
                                row["published_at"],
                                row["tags"],
                                row["text"],
                                text_seg,
                                text_seg,
                                row["dense"],
                            ),
                        )

    def delete_document(self, doc_id: str, version: int | None = None) -> int:
        with self._get_pool().connection() as connection:
            with connection.cursor() as cursor:
                if version is None:
                    cursor.execute(
                        f"DELETE FROM {self._table} WHERE doc_id = %s",
                        (doc_id,),
                    )
                else:
                    cursor.execute(
                        f"DELETE FROM {self._table} WHERE doc_id = %s AND doc_version = %s",
                        (doc_id, int(version)),
                    )
                return max(cursor.rowcount, 0)

    def drop_table(self) -> None:
        with self._get_pool().connection() as connection:
            connection.execute(f"DROP TABLE IF EXISTS {self._table}")

    def search_dense(self, vector: list[float], limit: int) -> list[dict[str, Any]]:
        with self._get_pool().connection() as connection:
            with connection.cursor(row_factory=dict_row) as cursor:
                cursor.execute(
                    f"""
                    SELECT chunk_id, doc_id, doc_version, section_path, chunk_index,
                           source_name, published_at, tags, text,
                           dense <=> %s::vector AS distance,
                           1 - (dense <=> %s::vector) AS dense_score
                    FROM {self._table}
                    ORDER BY distance ASC
                    LIMIT %s
                    """,
                    (vector, vector, limit),
                )
                return [dict(row) for row in cursor.fetchall()]

    def search_fulltext(self, query: str, limit: int) -> list[dict[str, Any]]:
        text_seg = " ".join(jieba.cut(query, cut_all=False)).strip()
        if not text_seg:
            return []
        with self._get_pool().connection() as connection:
            with connection.cursor(row_factory=dict_row) as cursor:
                cursor.execute(
                    f"""
                    SELECT chunk_id, doc_id, doc_version, section_path, chunk_index,
                           source_name, published_at, tags, text,
                           ts_rank_cd(tsv, plainto_tsquery('simple', %s)) AS text_score
                    FROM {self._table}
                    WHERE tsv @@ plainto_tsquery('simple', %s)
                    ORDER BY text_score DESC, chunk_id ASC
                    LIMIT %s
                    """,
                    (text_seg, text_seg, limit),
                )
                return [dict(row) for row in cursor.fetchall()]

    def aclose(self) -> None:
        if self._owns_pool and self._pool is not None:
            self._pool.close()
            self._pool = None