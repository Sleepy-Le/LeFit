# LeFit 阶段 01–04 交接文档

> 日期：2026-12-04
> 适用对象：阶段 05（训练计划与动作 Agent）
> 状态：阶段 01–04 已完成，含 A 段文件存储返工、B 段器械图片链路、C 段检索层返工。阶段 05 尚未实现。

## 1. 已完成阶段

| 阶段 | 内容 | 状态 |
|---|---|---|
| 01 | Go/Vue 工程骨架、鉴权、统一错误与响应、MySQL 迁移 | 完成 |
| 02 | 健身档案、身体指标、伤病条件、器械资料、管理端用户管理 | 完成 |
| 03 | 聊天会话、SSE、DeepSeek general、intent 路由、Redis checkpointer | 完成 |
| 04 | 知识文档、索引任务、PostgreSQL + pgvector 混合检索、引用、评测 | 完成（C 段返工后） |
| A/B/C 返工 | OSS 直传与私有读、器械图片、检索层迁移 | 完成并验收 |

## 2. 技术栈变更

| 能力 | 变更前 | 当前 |
|---|---|---|
| 文件存储 | 本地受控目录 | 阿里云 OSS，前端 STS 直传，私有 bucket，服务端签名 URL 读取 |
| 检索 | 旧独立向量数据库 + bge-m3 | PostgreSQL 16 + pgvector 0.8.7 + 百炼 `qwen3.7-text-embedding`（1024 维） |
| 全文检索 | 旧向量库内置 BM25 | PostgreSQL `tsvector` + `ts_rank_cd`（不是 BM25） |
| 中文分词 | 无 | jieba 精确模式写入 `text_seg` |
| 索引任务 | 旧向量库 collection | MySQL `knowledge_index_tasks` + Go worker 租约/重试 |
| 文本模型 | DeepSeek 兼容接口 | 不变 |
| 视觉模型 | 百炼 qwen-vl | 不变（图片确认/视觉能力独立配置） |

核心数据边界：

- MySQL 保存业务数据、知识文档元数据与索引任务。
- PostgreSQL 只保存 `kb_chunks_{version}` 分块、分词文本和向量。
- Python 不直接访问业务 MySQL；文档解析通过 Go 内部字节流接口。
- OSS 私有对象不落库 URL；Go 只签发 ≤15 分钟签名 URL。

## 3. 已验证

### 3.1 构建、测试与迁移

| 项目 | 命令 | 结果 |
|---|---|---|
| Go | `go build ./...`、`go vet ./...`、`go test ./... -count=1` | 全部通过 |
| Python lint | `uv run ruff check .` | All checks passed |
| Python 单测 | `uv run python -m pytest -q` | **67 passed, 6 skipped** |
| 真实 PG | `RUN_REAL_PG_TESTS=1 uv run python -m pytest tests/test_postgres_store.py` | **4 passed** |
| 真实评测测试 | `RUN_KNOWLEDGE_EVAL=1 uv run python -m pytest tests/evals/test_knowledge_eval.py` | **1 passed** |
| 前端 | `npm run typecheck`、`npm run test`、`npm run lint` | typecheck/lint 通过；**22 个 Vitest 通过** |
| MySQL 迁移 | `go run ./cmd/migrate up` | version **8**，dirty **0** |

### 3.2 OSS 存储

- bucket 私有：不带签名访问对象 → **403**。
- 签名 URL：`ttl_seconds=2` 时立即 **200 / 754 bytes**，4 秒后 **403**。
- STS 上传：68B PNG 直传、Confirm 返回 `ready`、1×1、`image/png`；签名 URL 读取内容一致。
- 越权：用户 A 请求他人 file 21 → `404 / 2006 FILE_NOT_FOUND`。
- 删除：器械图片 file 25 删除后对象不存在；知识文档 file 31 删除后 files 行软删、旧签名 URL 与对象均 **404**。
- 迁移幂等：本地文件迁移重复执行不重复上传；`migratefiles` 第二次 `total=0 skipped=2`。

### 3.3 PostgreSQL / 检索

- `\d+ kb_chunks_v1`：`dense vector(1024)`、HNSW `m=16 / ef_construction=200`、GIN(tsv)、`(doc_id, doc_version)` 索引。
- 512 维向量写入被 PostgreSQL 拒绝（真实 PG 测试）。
- `text` 保存原文；`text_seg` 为 jieba 精确模式空格分词；`tsv = to_tsvector('simple', text_seg)`。
- 当前正式文档 `fa8ac3c2-…` v1：5 个分块，索引任务 succeeded（attempts 1/3）。
- 真实检索：`膝盖内扣有什么风险？` 返回 5 条真实 source；无结果 `RPE 是什么意思？` 首句固定为“知识库中没有相关资料”。
- 混合检索实测：dense 20 条、全文 13 条（limit 20）→ RRF → 5 条。
- D1 验收：**23 项通过、0 项失败、0 项未执行**，见 `docs/d1-acceptance-2026-12-04.md`。

### 3.4 聊天与引用

- general 命中 request `8077c59b-…`：5 个 source，均来自 `fa8ac3c2-…`。
- general 无结果 request `2e22df52-…`：first delta 与 result 均以“知识库中没有相关资料”开头。
- 未开放 intent 仍返回 `3001 AI_CAPABILITY_NOT_AVAILABLE`，未回退 general。
- 引用只由检索结果生成，包含真实 `doc_id`、`chunk_id`、`section_path`、标题；模型不自造来源。

## 4. 未验证

以下项目不属于阶段 01–04 已完成范围，或未在本次验收中执行：

- 生产部署：HTTPS、Nginx、内部网络隔离、容器编排、备份与恢复（阶段 09）。
- Secure Cookie、CSRF、限流、安全响应头、生产日志审计策略（阶段 08/09）。
- 真实 JPEG 图片链路：当前真实验收使用 68B PNG；JPEG 分支存在但未单独做样例。
- 管理端“新建器械”的完整浏览器点击流程：创建/上传/发布由真实 API 验证，编辑回填已浏览器验证。
- 长会话摘要、真实并发压力、多实例 worker/缓存治理。
- 自动化浏览器 E2E：当前为真实 API + 人工浏览器验证，未固化为 Playwright 等 E2E。
- 生产 OSS 内网 endpoint：本机验收使用公网 endpoint；ECS 部署需切换内网 endpoint。
- 阶段 05 的训练计划/动作指导 Agent 尚未实现，相关 intent 目前按未开放能力返回 3001。

## 5. 已知缺口

| 缺口 | 说明 | 影响 |
|---|---|---|
| 旧知识文档源对象缺失 | 旧文档 `9cd6b27a-…` 的 OSS 对象返回 `NoSuchKey`，已下架；当前发布新文档 `fa8ac3c2-…`《深蹲动作指南》 | 旧文档不可恢复，旧任务保留 failed 历史记录 |
| 8 条 files 记录无本地源 | files 1、4–10 没有对应本地文件；`migratefiles` 报告 `db_rows_missing_local=8`；不是本地迁移失败 | 生产清理前需按业务归属复核，避免误删有效 OSS 对象 |
| 测试数据保留 | 开发库保留验收用户、管理员、聊天记录、软删文件、测试分类 | 不影响功能；上线前应清空或重建开发库 |
| `available_equipment` 未校验分类 ID | 档案保存的分类 ID 未校验是否存在（阶段 02 已知） | 阶段 05 做器械匹配前应补校验或改关联表 |
| 禁用账号刷新语义 | 禁用后刷新令牌返回 `1006 AUTH_REFRESH_REUSED`，不是 `1007` | 拒绝结果正确，但错误语义可优化 |
| 审计只记录成功操作 | `admin_audit_logs` 只记录成功事务 | 失败禁用/发布操作需阶段 08 补策略 |
| 器械单图 | 仅支持单张封面 | 多图需求需扩展 |
| 前端 bundle 偏大 | Element Plus 全量引入，约 1.0MB chunk 警告 | 生产优化项，不阻塞功能 |
| 全文查询 AND 语义 | `plainto_tsquery` 对长自然语言 query 可能返回 0 条全文命中，dense 仍可命中 | 若要求长 query 强全文命中，需调整 query parser 并复跑评测 |
| 知识覆盖小 | 当前 `kb_chunks_v1` 只有 1 篇正式文档、5 个分块 | 阶段 05 前应补足训练/动作资料 |

## 6. 迁移记录

### 6.1 本地文件 → OSS

| 项目 | 数量 |
|---|---:|
| 本地 `backend-go/uploads` 文件 | **2**（68B PNG） |
| 成功迁移 | **2**（files id 2、3，object key `dev/5/legacy/...`） |
| 失败 | **0** |
| 重复执行 | `migratefiles` 第二次 `total=0 success=0 failed=0 skipped=2` |
| 无本地源的 files 记录 | **8**（files 1、4–10；历史/OSS 直传数据，不计入本地迁移失败） |

验证：files 2、3 签名 URL 均 200，对象读取 68 bytes；本地原文件按约定保留至少 7 天。

### 6.2 检索索引

- `pg_schema.py up` 连续执行两次通过；`down`/`up` 成对通过。
- 当前表：`kb_chunks_v1`，5 个分块，1 篇已发布文档。
- 旧文档向量：0 行；无残留旧版本向量。
- 索引任务：`fa8ac3c2-…` v1 succeeded；旧文档 `9cd6b27a-…` failed（源对象缺失，历史记录）。

## 7. 评测基线

| 项目 | 值 |
|---|---|
| 数据集版本 | `knowledge-eval-v1`（SHA256 前 12 位 `cd9bb9ed311a`） |
| 规模 | 6 篇文档、24 个分块、34 条 query |
| 类别 | 动作 19、伤病 5、营养 6、计划 4 |
| Embedding | `qwen3.7-text-embedding`，1024 维 |
| 分块 | 目标 800 字、重叠 80 字（规范范围 400–800） |
| 分词 | jieba 精确模式 |
| 检索 | dense top20 + fulltext top20，RRF k=60，top5，阈值 0.35 |
| **Recall@5** | **1.0000** |
| **MRR** | **0.9853** |
| 无结果准确率 | **1.0000** |
| 评测日期 | **2026-12-03** |

报告：`docs/knowledge-eval-2026-12-03.md`。参数、数据集或模型变更后必须复跑，不得沿用本基线。

## 8. 目录结构变化

```text
backend-go/
  cmd/{api,migrate,adminseed,migratefiles,reindexknowledge}
  internal/
    ai/                         # 索引/校验/删除知识向量客户端
    file/                       # OSS 直传、确认、签名 URL、删除、配额
    knowledge/                  # 文档/版本/任务、worker、内部文件流
    platform/ossstore/          # OSS/STS 客户端与策略
  migrations/000002–000008      # 档案、文件、器械、管理员、知识
  configs/config.yaml

ai-service/
  app/clients/{embeddings,postgres,go_internal,llm}.py
  app/retrieval/{parser,chunking,indexer,search,citations,cache}.py
  migrations/0001_kb_chunks_v1.{up,down}.sql
  scripts/pg_schema.py
  tests/test_postgres_store.py
  tests/evals/{knowledge_cases.yaml,knowledge_eval.py,knowledge_docs/*}

frontend/
  src/api/{files,knowledge,equipment,profile,admin}.ts
  src/views/admin/{AdminKnowledgeView,AdminKnowledgeDetailView,...}.vue
  src/components/{FileImage,...}

deploy/
  docker/compose.pg.yaml
  nginx/nginx.conf

docs/
  compatibility-matrix.md
  error-codes.md
  phase-01/02/03-acceptance.md
  d1-acceptance-2026-12-04.md
  knowledge-eval-2026-12-03.md
  phase-04-rework-c.md
```

## 9. 运行与配置交接

当前本机服务：

- Go API：`http://127.0.0.1:8080`，内部接口 `127.0.0.1:8081`
- AI 服务：`http://127.0.0.1:8090`
- PostgreSQL：`127.0.0.1:5432`，容器 `lefit-pg`，数据卷 `lefit-pg_pg-data`
- MySQL：`127.0.0.1:3307`，容器 `lefit-mysql-dev`
- Redis Stack：`127.0.0.1:6379`，容器 `lefit-redis-dev`

关键环境变量：

- Go：`LEFIT_DATABASE_DSN`、`LEFIT_AUTH_JWT_SECRET`、`LEFIT_AI_INTERNAL_SECRET`、`LEFIT_OSS_*`、`LEFIT_PG_DSN`、`LEFIT_AI_BASE_URL`、`LEFIT_KNOWLEDGE_WORKER_ENABLED`
- Python：`DEEPSEEK_API_KEY`、`LEFIT_AI_INTERNAL_SECRET`、`LEFIT_AI_EMBEDDING_API_KEY`、`LEFIT_AI_EMBEDDING_BASE_URL`、`LEFIT_AI_EMBEDDING_MODEL`、`LEFIT_AI_EMBEDDING_DIMENSION`、`LEFIT_PG_DSN`
- Python 读取 `ai-service/.env` 覆盖根 `.env`；Go 不自动加载 `.env`。

注意：生产部署时 OSS endpoint 使用内网，MySQL/Redis/PostgreSQL/AI 内部端口不暴露到宿主机；仅 Nginx 对外。

## 10. 下一步：阶段 05

阶段 05（训练计划与动作 Agent）尚未实现。进入阶段 05 前应确认：

1. 现有 general 流、intent 路由、SSE、引用和 3001 分支可复用。
2. 档案 AI 上下文快照包含经验、目标、伤病状态；伤病 `unconfirmed` 必须先追问，不能默认健康。
3. 训练计划/动作指导/风险校验按 `04 §04.3.1` 在回答前执行检索；引用只回填检索值。
4. 阶段 05 不复刻检索参数；`04` 是检索/分块/缓存/评测的唯一规范来源。
5. 需要补足训练与动作知识文档，并基于新增资料复跑 `knowledge-eval-v1` 或新数据集版本。
6. 对未开放 intent 的 3001 行为做回归，避免阶段 05 接入后误回退 general。

交接结论：阶段 01–04 的代码、存储、检索、引用和评测基线可交付阶段 05 使用；生产部署与安全收口留给阶段 08/09。