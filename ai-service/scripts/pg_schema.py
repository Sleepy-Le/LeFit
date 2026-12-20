from __future__ import annotations

import argparse
import os
import re
from pathlib import Path

import psycopg

MIGRATIONS = Path(__file__).resolve().parents[1] / "migrations"


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Manage public knowledge and private memory projections"
    )
    parser.add_argument("action", choices=("up", "down", "memory-up", "memory-down"))
    parser.add_argument("--dsn", default=os.getenv("LEFIT_PG_DSN") or os.getenv("PG_DSN"))
    parser.add_argument(
        "--table-version",
        default=os.getenv("LEFIT_AI_KB_TABLE_VERSION") or os.getenv("KB_TABLE_VERSION") or "v1",
    )
    args = parser.parse_args()
    if not args.dsn:
        raise SystemExit("LEFIT_PG_DSN or --dsn is required")
    version = args.table_version.strip()
    if not re.fullmatch(r"[a-z0-9_]{1,32}", version):
        raise SystemExit("table-version must contain only lowercase letters, digits or underscores")

    table = f"kb_chunks_{version}"
    with psycopg.connect(args.dsn) as connection:
        if not args.action.startswith("memory-"):
            path = MIGRATIONS / f"0001_kb_chunks_v1.{args.action}.sql"
            sql = path.read_text(encoding="utf-8").format(
                table=table,
                dense_index=f"{table}_dense_hnsw",
                tsv_index=f"{table}_tsv_gin",
                doc_index=f"{table}_doc_version",
            )
            connection.execute(sql)
            print(f"{args.action}: {table}")
        if args.action != "down":
            action = args.action.removeprefix("memory-")
            path = MIGRATIONS / f"0002_personal_memory.{action}.sql"
            connection.execute(path.read_text(encoding="utf-8"))
            print(f"{action}: personal_memory_v1")


if __name__ == "__main__":
    main()
