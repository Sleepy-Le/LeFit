from __future__ import annotations

import argparse
import asyncio
import hashlib
import json
import sys
from datetime import datetime
from pathlib import Path
from typing import Any

import psycopg
import yaml

ROOT = Path(__file__).resolve().parents[2]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from app.clients.embeddings import EmbeddingClient  # noqa: E402
from app.clients.postgres import PostgresKnowledgeStore  # noqa: E402
from app.config import Settings  # noqa: E402
from app.retrieval.cache import TTLCache  # noqa: E402
from app.retrieval.chunking import OVERLAP_CHARS, TARGET_CHARS, chunk_sections  # noqa: E402
from app.retrieval.parser import parse_document  # noqa: E402
from app.retrieval.search import KnowledgeRetriever  # noqa: E402

EVAL_DIR = Path(__file__).parent
CASES_PATH = EVAL_DIR / "knowledge_cases.yaml"
DOCS_DIR = EVAL_DIR / "knowledge_docs"
SCHEMA_PATH = ROOT / "migrations" / "0001_kb_chunks_v1.up.sql"


class EvalGoClient:
    def __init__(self, documents: list[dict[str, Any]]) -> None:
        self.documents = documents

    async def get_knowledge_state(self, request_id: str) -> dict[str, Any]:
        return {"version": 1, "documents": self.documents}


def _schema_sql(table: str) -> str:
    return SCHEMA_PATH.read_text(encoding="utf-8").format(
        table=table,
        dense_index=f"{table}_dense_hnsw",
        tsv_index=f"{table}_tsv_gin",
        doc_index=f"{table}_doc_version",
    )


async def run_evaluation(table_version: str) -> dict[str, Any]:
    dataset = yaml.safe_load(CASES_PATH.read_text(encoding="utf-8"))
    dataset_hash = hashlib.sha256(CASES_PATH.read_bytes()).hexdigest()[:12]
    settings = Settings(
        _env_file=(ROOT.parent / ".env", ROOT / ".env"),
        kb_table_version=table_version,
    )
    table = f"kb_chunks_{table_version}"
    with psycopg.connect(settings.pg_dsn, autocommit=True) as connection:
        connection.execute(f"DROP TABLE IF EXISTS {table}")
        connection.execute(_schema_sql(table))

    embedding = EmbeddingClient(settings)
    store = PostgresKnowledgeStore(settings)
    indexed: list[tuple[str, str, str]] = []
    documents: list[dict[str, Any]] = []
    try:
        for document in dataset["documents"]:
            path = DOCS_DIR / document["file"]
            parsed = parse_document(path.read_bytes(), path.name, document["title"])
            chunks = chunk_sections(parsed.sections)
            vectors = await embedding.embed([chunk.text for chunk in chunks])
            rows = [
                {
                    "chunk_id": f"{document['doc_id']}:1:{chunk.chunk_index}",
                    "doc_id": document["doc_id"],
                    "doc_version": 1,
                    "section_path": chunk.section_path,
                    "chunk_index": chunk.chunk_index,
                    "source_name": path.name,
                    "published_at": int(datetime.now().timestamp()),
                    "tags": document.get("tags", ""),
                    "text": chunk.text,
                    "dense": vector,
                }
                for chunk, vector in zip(chunks, vectors, strict=True)
            ]
            await asyncio.to_thread(store.replace_version, document["doc_id"], 1, rows)
            for chunk in chunks:
                indexed.append(
                    (
                        f"{document['doc_id']}:1:{chunk.chunk_index}",
                        document["doc_id"],
                        chunk.text,
                    )
                )
            documents.append(
                {
                    "doc_id": document["doc_id"],
                    "title": document["title"],
                    "version": 1,
                }
            )

        retriever = KnowledgeRetriever(
            settings,
            embedding,
            store,
            EvalGoClient(documents),
            cache=TTLCache(0),
        )
        results: list[dict[str, Any]] = []
        for index, case in enumerate(dataset["cases"], start=1):
            expected_ids = _expected_ids(case, indexed)
            outcome = await retriever.search(
                case["query"],
                request_id=f"knowledge-eval-{index}",
                top_k=5,
            )
            retrieved = [item.chunk_id for item in outcome.items]
            matched = [chunk_id for chunk_id in retrieved if chunk_id in expected_ids]
            rank = next(
                (
                    position
                    for position, chunk_id in enumerate(retrieved, start=1)
                    if chunk_id in expected_ids
                ),
                0,
            )
            results.append(
                {
                    "query": case["query"],
                    "category": case["category"],
                    "expected": len(expected_ids),
                    "matched": len(matched),
                    "recall": len(matched) / len(expected_ids),
                    "rank": rank,
                    "rr": 1.0 / rank if rank else 0.0,
                    "top1": retrieved[0] if retrieved else "",
                }
            )

        no_result_ok = 0
        no_result_results: list[dict[str, Any]] = []
        for index, query in enumerate(dataset.get("no_result_queries", []), start=1):
            outcome = await retriever.search(
                query,
                request_id=f"knowledge-eval-nr-{index}",
                top_k=5,
            )
            ok = not outcome.items
            if ok:
                no_result_ok += 1
            no_result_results.append({"query": query, "ok": ok, "items": len(outcome.items)})

        categories: dict[str, list[dict[str, Any]]] = {}
        for result in results:
            categories.setdefault(result["category"], []).append(result)
        category_metrics = {
            category: {
                "cases": len(rows),
                "recall_at_5": sum(row["recall"] for row in rows) / len(rows),
                "mrr": sum(row["rr"] for row in rows) / len(rows),
            }
            for category, rows in categories.items()
        }

        return {
            "dataset": {
                "version": dataset["version"],
                "hash": dataset_hash,
                "documents": len(documents),
                "chunks": len(indexed),
                "cases": len(results),
            },
            "parameters": {
                "embedding_model": settings.embedding_model,
                "embedding_dimension": settings.embedding_dimension,
                "chunk_target": TARGET_CHARS,
                "chunk_overlap": OVERLAP_CHARS,
                "segmentation": "jieba exact",
                "dense_limit": settings.retrieval_dense_limit,
                "fulltext_limit": settings.retrieval_fulltext_limit,
                "rrf_k": settings.retrieval_rrf_k,
                "top_k": 5,
                "min_similarity": settings.retrieval_min_similarity,
                "table": table,
            },
            "metrics": {
                "recall_at_5": sum(row["recall"] for row in results) / len(results),
                "mrr": sum(row["rr"] for row in results) / len(results),
                "no_result_accuracy": no_result_ok / max(1, len(no_result_results)),
                "categories": category_metrics,
            },
            "cases": results,
            "no_result_queries": no_result_results,
            "date": datetime.now().astimezone().date().isoformat(),
        }
    finally:
        await embedding.aclose()
        store.aclose()
        with psycopg.connect(settings.pg_dsn, autocommit=True) as connection:
            connection.execute(f"DROP TABLE IF EXISTS {table}")


def _expected_ids(case: dict[str, Any], indexed: list[tuple[str, str, str]]) -> set[str]:
    expected: set[str] = set()
    for spec in case["expected"]:
        matches = {
            chunk_id
            for chunk_id, doc_id, text in indexed
            if doc_id == spec["doc_id"] and spec["contains"] in text
        }
        if not matches:
            raise SystemExit(
                f"eval dataset error: no chunk in {spec['doc_id']} contains {spec['contains']!r}"
            )
        expected.update(matches)
    return expected


def render_markdown(report: dict[str, Any]) -> str:
    dataset = report["dataset"]
    params = report["parameters"]
    metrics = report["metrics"]
    lines = [
        "# 知识检索评测报告（阶段 04 返工 C 段）",
        "",
        f"- 日期：{report['date']}",
        f"- 数据集：`{dataset['version']}`（SHA256 前 12 位：`{dataset['hash']}`）",
        f"- 数据规模：{dataset['documents']} 篇文档、{dataset['chunks']} 个分块、"
        f"{dataset['cases']} 条 query",
        "- 构造方式：本地 6 篇健身资料按标题/段落切分；人工编写 query，标注期望 "
        "`doc_id` 与必须包含的原文片段，运行时映射到具体分块；覆盖动作、伤病、营养、计划。",
        f"- 检索表：`{params['table']}`",
        "",
        "## 参数",
        "",
        "| 参数 | 值 |",
        "|---|---|",
        f"| Embedding 模型 | `{params['embedding_model']}`，{params['embedding_dimension']} 维 |",
        f"| 分块 | 目标 {params['chunk_target']} 字，重叠 {params['chunk_overlap']} 字 |",
        f"| 分词 | {params['segmentation']} |",
        f"| 召回 | 稠密 top {params['dense_limit']} + 全文 top {params['fulltext_limit']} |",
        f"| 融合 | RRF k={params['rrf_k']}，取 top {params['top_k']} |",
        f"| 无结果阈值 | 稠密 top1 < {params['min_similarity']} 且全文 top1 ≤ 0 |",
        "",
        "## 指标",
        "",
        f"- **Recall@5：{metrics['recall_at_5']:.4f}**",
        f"- **MRR：{metrics['mrr']:.4f}**",
        f"- 无结果 query 准确率：{metrics['no_result_accuracy']:.4f}",
        "",
        "### 分类",
        "",
        "| 类别 | 用例数 | Recall@5 | MRR |",
        "|---|---:|---:|---:|",
    ]
    for category, values in sorted(metrics["categories"].items()):
        lines.append(
            f"| {category} | {values['cases']} | {values['recall_at_5']:.4f} | "
            f"{values['mrr']:.4f} |"
        )
    lines.extend(
        [
            "",
            "## 逐条结果",
            "",
            "| # | query | 类别 | 命中 | 首个期望排名 | Recall | Top1 chunk |",
            "|---:|---|---|---:|---:|---:|---|",
        ]
    )
    for index, row in enumerate(report["cases"], start=1):
        lines.append(
            f"| {index} | {row['query']} | {row['category']} | "
            f"{row['matched']}/{row['expected']} | {row['rank'] or '-'} | "
            f"{row['recall']:.2f} | `{row['top1']}` |"
        )
    lines.extend(
        [
            "",
            "## 无结果 query",
            "",
            "| query | 结果 | 返回条数 |",
            "|---|---|---:|",
        ]
    )
    for row in report["no_result_queries"]:
        lines.append(f"| {row['query']} | {'通过' if row['ok'] else '失败'} | {row['items']} |")
    lines.extend(
        [
            "",
            "## 复现命令",
            "",
            "```powershell",
            "cd ai-service",
            "uv run python tests/evals/knowledge_eval.py "
            "--table-version eval_v1 --report ../docs/knowledge-eval-2026-12-03.md",
            "```",
            "",
            "本报告只记录真实执行结果；参数或数据集变化后必须复跑，不能沿用旧指标。",
        ]
    )
    return "\n".join(lines) + "\n"


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--table-version",
        default="eval_v1",
        help="evaluation-only table version, e.g. v1 or eval_v1",
    )
    parser.add_argument("--report", help="write markdown report to this path")
    args = parser.parse_args()

    report = asyncio.run(run_evaluation(args.table_version))
    markdown = render_markdown(report)
    if args.report:
        Path(args.report).write_text(markdown, encoding="utf-8")
    print(markdown)
    print(json.dumps(report["metrics"], ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()