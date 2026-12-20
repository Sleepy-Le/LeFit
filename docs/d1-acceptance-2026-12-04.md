# D1 验收记录（02 §02.6、04 §04.6、存储/检索专项）

> 日期：2026-12-04
> 环境：Go 1.27.3、Node 24.15.0、Python 3.13.2、MySQL 8.0.36（3307）、PostgreSQL 16.16 + pgvector 0.8.7（5432）、Redis Stack 7.2.0、真实 OSS `lefit-photo`、真实百炼 `qwen3.7-text-embedding`
> 结果：**23 项通过，0 项失败，0 项未执行**（3 项原失败已修复并复测）

## 02 §02.6

| 条款 | 结果 | 证据 |
|---|---|---|
| 用户无法通过替换 ID 读取/修改他人档案、指标、条件或文件 | 通过 | 真实 API：A/B 档案 80.5/70.5；指标各 2 条，首条 80.1/70.1；B 改 A 条件 → `404/2002 PROFILE_CONDITION_NOT_FOUND`，B 条件数 0；A 请求他人文件 → `404/2006 FILE_NOT_FOUND`。归属过滤在 SQL `WHERE user_id=?` / `id=? AND user_id=?`。 |
| “未知伤病”不当作“无伤病”；active/recovered 可区分 | 通过 | 新档案初始 `injury_status=unconfirmed`；新增 active → `has_conditions`；提交 `none` → `409/2011 INJURY_STATUS_INVALID`；改 recovered 后 `none` 成功；条件列表返回 `recovered`。 |
| 器械下架后 USER 列表与详情都不可访问 | 通过 | 真实 API：草稿列表 total=0、详情 `404/2003`、图片 `404/2006`；发布后 total=1、详情字段 2/1/1/1、图片 200（68B）；再次下架后 total=0、详情 `2003`、图片 `2006`。 |
| 器械详情字段、首次档案引导和聚合页空状态有前端与接口验证 | 通过 | 浏览器：新用户 `/profile` 显示“还没有训练档案”和“开始填写档案”，训练计划/饮食打卡/姿态课程 3 个空状态卡片；`/equipment/2` 显示图片、使用步骤 3 条、目标肌群 2 条、常见错误 2 条、注意事项 1 条。前端 `typecheck`、22 个 Vitest、lint 全部通过。 |

## 04 §04.6

| 条款 | 结果 | 证据 |
|---|---|---|
| 已发布文档能以真实引用返回；下架/删除后不再检索 | 通过 | 临时文档发布后检索命中 `038c5fe1-…:1:0`；下架后 0 条；删除后 0 条，PG 中该 doc_id 分块为 0。当前正式文档 `fa8ac3c2-…` 5 个分块。 |
| 表字段、维度、HNSW/GIN 索引符合 04 §04.1.2 | 通过 | `\d+ kb_chunks_v1`：`vector(1024)`、`hnsw (dense vector_cosine_ops) WITH (m='16', ef_construction='200')`、`gin (tsv)`；真实 PG 测试 4 passed。 |
| `text`/`text_seg` 职责分离，引用返回原文 | 通过 | 分块行 `text` 为原文，`text_seg` 为空格分隔 jieba 词；真实检索返回的 top1 文本包含于恢复后的对象文件，snippet 与原文前缀逐字一致。 |
| 任务重试、幂等提交、worker 重启恢复、失败/无结果区分 | 通过 | 失败任务 retry 后 `pending/attempts=0`，重新按 1→2→3 退避并最终 `failed`；同一版本重复 publish 两次均 200，task 数仍 1、chunks 仍 5；重启 API 后待处理任务被重新领取；任务 `failed` 与检索空结果可区分。 |
| 中文关键字与语义查询均有样例 | 通过 | 关键字 `训练`：dense 20、全文 13（limit 20）、RRF 5；语义查询 `深蹲时膝盖内扣怎么纠正`：dense 20、RRF 5；无结果 `今天天气怎么样？` → 0。 |
| `general` 有结果返回真实 chunk_id；无结果明确说明；可按 request_id 追踪 | 通过 | 有结果：request `8077c59b-…` 返回 5 个真实 source，均为 `fa8ac3c2-…`。无结果：request `2e22df52-1dae-4aa3-9ef2-85a0085e44ad` 的 first delta 与 result 均以“知识库中没有相关资料”开头；`e42c0f52-…`、`88e098d9-…` 同样明确说明。 |
| 评测集不少于 30 条，报告五项基线 | 通过 | `knowledge-eval-v1`：34 条 query、6 篇文档、24 个分块；真实 qwen Recall@5 **1.0000**、MRR **0.9853**、无结果准确率 **1.0000**；报告含参数、指标、日期、数据集版本、Embedding 模型，见 `docs/knowledge-eval-2026-12-03.md`。 |

## 存储侧专项

| # | 检查 | 结果 | 证据 |
|---:|---|---|---|
| 1 | bucket 私有，不带签名访问返回 403 | 通过 | 公网 URL 直接 GET `dev/24/.../8a374233….md` → **403**。 |
| 2 | 签名 URL 有效期内可读，过期失败 | 通过 | `ttl_seconds=2`：立即 200、754 bytes；4 秒后 **403**。 |
| 3 | 越权用户请求他人对象被拒绝 | 通过 | 用户 A 请求他人 file 21 → `404/2006`；管理员签名成功。 |
| 4 | 迁移脚本重复执行不产生重复对象 | 通过 | 临时相对 key 文件：第一次 `id=28 ok`、`success=1`；第二次 `total=0 skipped=3`；目标对象只上传一次，清理后对象 404。 |
| 5 | 删除器械/文档后对象真实消失 | 通过 | 器械：file 25 删除后对象 `oss object not found`。文档：修复后删除临时文档 file 31 → file 31 `deleted_at` 已写入，删除前签名 URL 与对象读取均 **404**。 |
| 6 | 日志中无 object key、签名 URL、AK | 通过 | 修复后 5xx OSS 错误日志仅含 `error_key=FILE_STORAGE_UNAVAILABLE`、`error_message`、`request_id`；grep object key、`Signature=`、`LTAI`、`AccessKey` 均为空。 |

## 检索侧专项

| # | 检查 | 结果 | 证据 |
|---:|---|---|---|
| 7 | 全量重建完成，无残留旧向量 | 通过 | `kb_chunks_v1` 仅有 `fa8ac3c2-…` v1 的 5 行；旧文档 `9cd6b27a-…` 0 行；`knowledge_base_state.version=24`。 |
| 8 | 表结构与索引参数符合 04 §04.1.2 | 通过 | `\d+ kb_chunks_v1` 显示 `vector(1024)`、HNSW `m=16/ef_construction=200`、GIN(tsv)、`(doc_id,doc_version)`。 |
| 9 | 维度校验有效 | 通过 | 真实 PG `tests/test_postgres_store.py` 4 passed，其中 512 维写入被拒。 |
| 10 | `text`/`text_seg` 职责分离 | 通过 | SQL 抽样：`text` 原文 54 字，`text_seg` 为空格分隔词；`tsv` 由 `to_tsvector('simple', text_seg)` 生成。 |
| 11 | 混合检索 20+20 → RRF → 5；无结果明确 | 通过 | 24 分块评测表：dense 20、全文 13（limit 20）、RRF 5；`今天天气怎么样？` 0 条，通用消息包含“知识库中没有相关资料”。 |
| 12 | 评测基线五项信息齐全 | 通过 | 见 `docs/knowledge-eval-2026-12-03.md`；34 条、Recall@5 1.0000、MRR 0.9853、日期 2026-12-03、模型 `qwen3.7-text-embedding`。 |

## 原失败项与修复记录

### 1. 删除知识文档不删除源文件/对象（已修复）

- 原因：`knowledge.Service.DeleteDocument` 只调用 `cleanupVectors`；`knowledge_document_versions.file_id` 对应的 files 行和 OSS object 未删除。原证据：临时文档删除后 file 27 仍 `ready`，object 可读，旧签名 URL 200。
- 修复：`internal/knowledge/service/service.go` 注入 `FileDeleter`，`cmd/api/main.go` 传入 `fileService`；删除文档后收集各版本 file_id，经 `IsFileReferenced` 排除共享文件，再调用 `DeleteSystem`。新增 `TestDeleteDocumentDeletesUnreferencedVersionFiles`。
- 复测：file 31 删除前签名 URL 200；删除临时文档后 file 31 `deleted_at=2026-12-04 08:46:41`，签名 URL 404、object 404。

### 2. 5xx 日志泄露 object key（已修复）

- 原因：`middleware.ErrorHandler` 记录完整 `appErr`；`apperr.Error()` 拼接 cause，OSS SDK 的 `Head/Get` 错误包含请求 URL 和 object key。
- 修复：新增 `apperr.LogValue`；`middleware.ErrorHandler` 只记录 `error_key`、`error_message`、`request_id` 或错误类型；`file/service`、`equipment/service` 中 OSS 相关日志同样改用 `apperr.LogValue`。新增 `TestLogValueRedactsCause`、`TestErrorHandlerDoesNotLogSensitiveCause`。
- 复测：隔离 API 指向不可达 OSS，Confirm 返回 503；日志仅 `FILE_STORAGE_UNAVAILABLE / 文件存储服务暂时不可用 / request_id`，grep object key、`Signature=`、`LTAI` 均为空。

### 3. general 无结果说明不稳定（已修复）

- 原因：仅靠 system prompt 约束；模型对 RPE 问题（原 request `8c95ce26-…`）直接回答常识，未说明知识库无资料。
- 修复：`ai-service/app/api/routes_chat.py` 在检索为空且模型首个非空 delta 到达前，强制发出固定 `delta`“知识库中没有相关资料。\n\n”，并写入 result/持久化内容；`app/agents/general.py` 提示模型不要重复该句。新增 `test_stream_emits_no_knowledge_notice_before_model_delta`。
- 复测：request `2e22df52-1dae-4aa3-9ef2-85a0085e44ad` 的 first delta 和 result 均以“知识库中没有相关资料”开头。

## 测试与清理

- Go：`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全部通过。
- Python：`ruff` 通过；`67 passed, 6 skipped`；真实 PG 4 passed。
- 前端：`typecheck` 通过；22 个 Vitest 通过；lint 通过。
- 已清理 D1 临时文件/分类和隔离 API；测试账号与聊天记录保留在开发库。主 API/AI 服务继续运行。