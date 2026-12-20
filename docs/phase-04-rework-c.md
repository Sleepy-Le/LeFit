# 阶段 01–04 返工 C 段（检索层）交付记录

> 日期：2026-12-03
> 状态：C1–C7 完成。原已发布文档的 OSS 源对象已丢失，按用户确认下架旧文档，并用本地 `squat.md` 新建《深蹲动作指南》完成上传、索引、发布和全量重建；34 条真实评测通过。

## 1. 改动文件清单

### 新增

- `ai-service/app/clients/postgres.py`：PostgreSQL 连接池、`kb_chunks_{version}` 表访问、稠密/全文检索、版本替换与删除。
- `ai-service/migrations/0001_kb_chunks_v1.up.sql`：`vector` 扩展、`kb_chunks_v1` 表、HNSW/GIN/版本索引。
- `ai-service/migrations/0001_kb_chunks_v1.down.sql`：删除检索表。
- `ai-service/scripts/pg_schema.py`：`up` / `down` 建表脚本，表版本参数化且可重复执行。
- `ai-service/tests/test_postgres_store.py`：真实 PostgreSQL 集成测试（结构、512 维拒绝、原文/分词分离、稠密/全文检索、引用逐字一致）。
- `backend-go/internal/knowledge/internal_handler.go`：内部知识库状态与文档字节流接口。
- `backend-go/cmd/reindexknowledge/main.go`：全量重建时重置已发布文档索引任务。
- `deploy/docker/compose.pg.yaml`：PostgreSQL 16 + pgvector 本地编排。

### 修改

- `ai-service/pyproject.toml`、`ai-service/uv.lock`：移除旧向量库依赖；加入 `psycopg[binary]==3.3.9`、`pgvector==0.5.1`、`psycopg-pool==3.3.3`、`jieba==0.42.1`。
- `ai-service/app/config.py`：`PG_DSN`、`PG_POOL_MAX`、`KB_TABLE_VERSION`、Embedding 配置；服务目录 `.env` 覆盖根 `.env`；批量上限由客户端按 20 拆分。
- `ai-service/app/clients/embeddings.py`：`qwen3.7-text-embedding`、显式 `dimensions=1024`、默认批量 16、单批超时 30 秒、超 20 自动拆分、无 instruct/稀疏输出。
- `ai-service/app/clients/go_internal.py`：按 `file_id` 从 Go 内部接口读取文档字节流，不持有 OSS 凭证。
- `ai-service/app/retrieval/indexer.py`：解析、分块、Embedding、PostgreSQL 事务写入；失败映射 `AI_INDEX_FAILED`。
- `ai-service/app/retrieval/search.py`：稠密 + 全文 RRF，`text_score` 命名，阈值无结果判定，当前发布版本过滤，查询缓存。
- `ai-service/app/retrieval/citations.py`：引用只来自检索结果，含 `doc_id`、`chunk_id`、`section_path`、`title`，`snippet` 为原文前缀。
- `ai-service/app/retrieval/chunking.py`、`parser.py`：按标题层级与段落切分；入库 `text` 保持原文。
- `ai-service/app/api/routes_health.py`、`routes_knowledge.py`、`schemas/knowledge.py`、`main.py`、`errors.py`：PostgreSQL 健康检查、内部检索/索引接口、`AI_RETRIEVAL_FAILED` / `AI_INDEX_FAILED`。
- `ai-service/tests/test_embeddings.py`、`test_indexer.py`、`test_search.py`、`test_citations.py`：批量拆分、维度校验、RRF/阈值/版本过滤、引用字段测试。
- `ai-service/tests/evals/knowledge_eval.py`、`knowledge_cases.yaml`、`knowledge_docs/*.md`、`test_knowledge_eval.py`：34 条评测集与评测脚本。
- `backend-go/internal/ai/client.go`、`types.go`：索引请求、`file_id` 传递、向量删除调用。
- `backend-go/internal/knowledge/router.go`、`repository/repository.go`、`service/worker.go`、`cmd/api/main.go`：内部路由、当前发布版本状态、可靠任务 worker 与接线。
- `backend-go/internal/platform/ossstore/store.go`、`store_test.go`：内部文档读取改用 STS `oss:GetObject` 临时凭证；缺失对象映射为 404。
- `deploy/docker/.env.example`：PostgreSQL 本地凭据示例。
- `docs/compatibility-matrix.md`、`docs/error-codes.md`、`README.md`：PostgreSQL/pgvector、C 段验证命令与评测说明。

### 删除

- 旧向量库容器与本地编排、collection 初始化代码、旧向量库依赖、测试桩与文档引用。
- `deploy/embedding/`、`docs/phase-04-acceptance/`、旧向量库客户端与测试桩。
- 全仓库旧向量库关键词搜索为空（不含已删除的生成缓存）。

## 2. 建表 SQL

`ai-service/migrations/0001_kb_chunks_v1.up.sql`（`{table}` 等占位符由 `pg_schema.py` 按 `KB_TABLE_VERSION` 替换）：

```sql
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS {table} (
    chunk_id TEXT PRIMARY KEY,
    doc_id TEXT NOT NULL,
    doc_version INT NOT NULL,
    section_path TEXT NOT NULL,
    chunk_index INT NOT NULL,
    source_name TEXT NOT NULL,
    published_at BIGINT NOT NULL,
    tags TEXT NOT NULL DEFAULT '',
    text TEXT NOT NULL,
    text_seg TEXT NOT NULL,
    tsv TSVECTOR NOT NULL,
    dense VECTOR(1024) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS {dense_index}
    ON {table} USING hnsw (dense vector_cosine_ops)
    WITH (m = 16, ef_construction = 200);

CREATE INDEX IF NOT EXISTS {tsv_index}
    ON {table} USING gin (tsv);

CREATE INDEX IF NOT EXISTS {doc_index}
    ON {table} (doc_id, doc_version);
```

`down`：

```sql
DROP TABLE IF EXISTS {table};
```

## 3. 索引重建记录

在 `deploy/docker/compose.pg.yaml` 的 `lefit-pg`（127.0.0.1:5432）上执行：

```text
pg_schema.py up   -> up: kb_chunks_v1
pg_schema.py up   -> up: kb_chunks_v1      # 幂等
pg_schema.py down -> down: kb_chunks_v1
pg_schema.py up   -> up: kb_chunks_v1
新文档上传/确认   -> file_id=21，754 bytes，text/markdown，ready
新文档索引        -> document_id=6，doc_id=fa8ac3c2-…，version 1 indexed
新文档发布        -> published_version=1
旧文档下架        -> document_id=2，status=unpublished
reindexknowledge  -> requeued=1 inserted=0
knowledge_base_state.version = 18
knowledge_index_tasks: 新文档 succeeded，attempts=1；旧文档 failed（源对象缺失）
kb_chunks_v1: 5 行，1 篇文档
```

`\d+ kb_chunks_v1` 关键输出：

```text
dense       | vector(1024) | not null
"kb_chunks_v1_dense_hnsw" hnsw (dense vector_cosine_ops) WITH (m='16', ef_construction='200')
"kb_chunks_v1_tsv_gin" gin (tsv)
```

原已发布文档 2 的 OSS 对象 `documents/2026/12/9fdc421c-5ceb-4d9c-8b74-64741fd6ae6c.md` 返回 `NoSuchKey`，同前缀其他对象也不存在，无法恢复原内容。用户确认后，用本地 `ai-service/tests/evals/knowledge_docs/squat.md` 新建文档 6《深蹲动作指南》，没有把新内容冒充为原文档。

上传走真实 STS 直传；确认、读取和签名 URL 读路径已改用 STS `oss:GetObject` 临时凭证（永久 AK 只有写权限）。新文档索引写入 5 个分块，`text` 为原文、`text_seg` 为 jieba 分词；真实检索 `深蹲时膝盖内扣怎么纠正` 的 top1 为 `fa8ac3c2-…:1:1`（dense 0.7894），`今天天气怎么样？` 返回 0 条。

## 4. 评测结果表

| 项目 | 值 |
|---|---|
| 数据集版本 | `knowledge-eval-v1`（34 条 query，6 篇文档，24 个分块） |
| 类别 | 动作指导 19、伤病禁忌 5、营养 6、计划 4 |
| Embedding | `qwen3.7-text-embedding`，1024 维 |
| 分块 | 目标 400–800 字，重叠 80 字 |
| 分词 | jieba 精确模式 |
| 检索 | 稠密 top20 + 全文 top20，RRF k=60，top5，阈值 0.35 |
| Recall@5 | **1.0000** |
| MRR | **0.9853** |
| 无结果 query 准确率 | **1.0000** |
| 日期 | 2026-12-03 |

评测使用真实 `qwen3.7-text-embedding` 与真实 PostgreSQL，报告见 `docs/knowledge-eval-2026-12-03.md`。分类结果：动作指导 Recall@5 1.0000 / MRR 0.9737（19 条），伤病 1.0000 / 1.0000（5 条），营养 1.0000 / 1.0000（6 条），计划 1.0000 / 1.0000（4 条）。

`RUN_KNOWLEDGE_EVAL=1 uv run python -m pytest tests/evals/test_knowledge_eval.py`：1 passed。评测临时表 `kb_chunks_eval_v1` / `kb_chunks_eval_test` 均已自动删除。

## 5. 验收断言

| # | 断言 | 状态 |
|---:|---|---|
| 1 | `\d+ kb_chunks_v1` 能看到 `VECTOR(1024)`、HNSW、GIN | 通过 |
| 2 | 写入 512 维向量被拒绝，有测试 | 通过（真实 PG 集成测试） |
| 3 | 引用文本与原文逐字一致，未被分词 | 通过（真实 PG 检索 + 引用测试） |
| 4 | 全仓库搜旧向量库关键词结果为空 | 通过 |
| 5 | 评测报告含五项基线信息 | 通过（参数、指标、日期、数据集版本、Embedding 模型） |
| 6 | 已发布文档可检索，下架文档不返回 | 通过（新文档 5 个分块；旧文档已下架；无结果 query 返回 0） |

## 6. 复现命令

```powershell
cd deploy/docker
Copy-Item .env.example .env
docker compose -f compose.pg.yaml up -d

cd ../../ai-service
uv run python scripts/pg_schema.py up --table-version v1
$env:RUN_REAL_PG_TESTS = "1"
uv run python -m pytest tests/test_postgres_store.py

cd ../backend-go
go run ./cmd/reindexknowledge
# 保持 cmd/api 与 ai-service 运行，worker 会领取 pending 任务

cd ../ai-service
$env:RUN_KNOWLEDGE_EVAL = "1"
uv run python -m pytest tests/evals/test_knowledge_eval.py
uv run python tests/evals/knowledge_eval.py --table-version eval_v1 --report ../docs/knowledge-eval-2026-12-03.md
```

真实 Embedding 密钥已配置在 `ai-service/.env`。新文档已完成上传、确认、建文档、索引、发布和全量重建；发布/下架会递增知识库版本并失效检索缓存。评测不得用 mock 或估算值替代。