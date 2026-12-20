# 兼容性矩阵（初稿）

> 检查日期：2026-12-02
> 复核日期：2026-12-02（复跑全部验证命令；Docker 引擎已启动）
> 操作系统：Windows 11 Home China 10.0.26200（x64）
> 检查时 Shell：Git Bash
> 项目目录：`D:\Desktop\LeFit项目`（阶段 01–06 源码；阶段 06 于 2026-12-04 验收）

## 工具版本与可用性

| 工具 | 版本 | 验证方式 | 是否可用 | 备注 |
| --- | --- | --- | --- | --- |
| Go | go1.27.3 windows/amd64 | `go version` | 可用 | 平台架构与本机（Windows x64）匹配 |
| Node.js | v24.15.0 | `node --version` | 可用 | 满足常见前端构建/工具链运行需求 |
| npm | 11.12.1 | `npm --version` | 可用 | 随 Node.js 安装，可正常输出版本 |
| MySQL | 客户端 8.0.36（MySQL Community Server - GPL）；服务端服务 `MySQL80` 运行中，监听 3306 / 33060 | `mysql --version`；`Get-Service MySQL80`；`netstat -ano`；`mysqladmin --connect-timeout=3 -h 127.0.0.1 -u root ping` | 服务可用；登录凭据未验证 | 服务端已启动且端口可连接；使用空密码 root 连接被拒绝（Access denied），实际账号密码待确认 |
| Docker | Client 29.9.3（build 5457199）；Server 29.9.3 | `docker --version`；`docker version`；`docker info`；`docker ps` | 可用 | 复核时守护进程已启动，Client 与 Server 版本一致（linux/x86_64），`docker ps` 正常返回 |

## 验证依据

### Go

```text
go version go1.27.3 windows/amd64
```

### Node.js / npm

```text
v24.15.0
11.12.1
```

### MySQL

- Windows 服务：`MySQL80`，状态 `Running`
- 端口监听：`0.0.0.0:3306`、`[::]:3306`、`0.0.0.0:33060`、`[::]:33060`（PID 8048）
- 连接测试：`mysqladmin ... ping` 返回 `Access denied for user 'root'@'localhost' (using password: NO)`，说明服务端可达，但凭据不正确/未配置。

### Docker

- `docker --version`：`Docker version 29.9.3, build 5457199`
- `docker version`：Client=29.9.3，Server=29.9.3
- `docker info`：OSType=linux，Arch=x86_64
- `docker ps`：正常返回，当前无运行中的容器。

## 复核命令

```powershell
go version
node --version
npm --version
mysql --version
Get-Service MySQL80
netstat -ano | Select-String ":3306"
mysqladmin --connect-timeout=3 -h 127.0.0.1 -u root ping
docker --version
docker info
```

MySQL 凭据确认后，可用以下命令验证服务端版本与登录：

```powershell
mysql -h 127.0.0.1 -u <用户名> -p -e "SELECT VERSION();"
```

## 项目依赖（阶段 01，2026-12-02）

### 后端（`backend-go/go.mod`）

| 依赖 | 版本 |
| --- | --- |
| github.com/gin-gonic/gin | v1.10.0 |
| gorm.io/gorm | v1.25.12 |
| gorm.io/driver/mysql | v1.5.7 |
| github.com/golang-migrate/migrate/v4 | v4.18.1 |
| github.com/golang-jwt/jwt/v5 | v5.2.1 |
| golang.org/x/crypto | v0.31.0 |
| github.com/go-playground/validator/v10 | v10.23.0 |
| github.com/spf13/viper | v1.19.0 |
| github.com/google/uuid | v1.6.0 |
| github.com/stretchr/testify | v1.12.1 |
| github.com/redis/go-redis/v9 | v9.24.1 |

### 前端（`frontend/package.json`，`package-lock.json` 锁定）

| 依赖 | 版本 |
| --- | --- |
| vue | 3.5.13 |
| vue-router | 4.5.0 |
| pinia | 2.3.0 |
| element-plus | 2.9.1 |
| axios | 1.7.9 |
| vite | 6.0.5 |
| typescript | 5.7.2 |
| vue-tsc | 2.1.10 |
| vitest | 3.0.5 |
| eslint | 9.17.0 |

### 已执行验证

- `go build ./...`、`go vet ./...`、`go test ./...` 通过（2026-12-02）。
- `npm install`（346 包）、`npm run typecheck`、`npm run test`（9 个用例）、`npm run lint`、`npm run build` 通过（2026-12-02）。
- `npm ls --depth=0` 与 `package.json` 一致，无 invalid peer 提示。
- MySQL 8.0.36 已通过 Docker 临时容器验证（镜像 `docker.m.daocloud.io/library/mysql:8.0.36`，Digest `sha256:a532724022429812ec797c285c1b540a644c15e248579c6bfdf12a8fbaab4964`，仅绑定 `127.0.0.1:3307`）：`migrate up` → `down all` → `up`、`adminseed` 幂等、注册/登录/刷新轮换/复用检测/禁用登录均通过（2026-12-02）。鉴权中间件也已用真实库验证：USER 访问 `/api/v1/admin/ping` 返回 403，ADMIN 返回 200，`/api/v1/users/me` 正常，禁用账号的既有访问令牌被逐请求拒绝（1007）。Docker Hub 直连不可达，`docker.1ms.run` 返回 503。

升级任一依赖须更新本表、`go.mod`/`go.sum` 或 `package-lock.json`，并重跑以上验证命令。

## 项目依赖（阶段 08 限流切片，2026-12-05）

| 依赖 | 版本 | 说明 |
|---|---|---|
| github.com/redis/go-redis/v9 | v9.24.1 | Go 限流与共享缓存客户端 |
| github.com/stretchr/testify | v1.12.1 | `go mod tidy` 解析后版本 |
| golang.org/x/sys | v0.50.0 | go-redis 间接依赖 |
| github.com/klauspost/cpuid/v2 | v2.4.0 | go-redis 间接依赖 |
| github.com/cespare/xxhash/v2 | v2.3.0 | go-redis 间接依赖 |
| go.uber.org/atomic | v1.12.0 | go-redis 间接依赖 |

Redis Stack 仍使用 `redis/redis-stack-server:7.2.0-v10`；Go 使用 DB 1，Python checkpointer 使用 DB 0。

## 阶段 08 缓存切片（2026-12-05）

- Go 共享缓存使用 `github.com/redis/go-redis/v9` 与 `golang.org/x/sync/singleflight`；设备分类/列表 5 分钟、详情 10 分钟、档案快照 60 秒。
- Python 检索缓存 1800 秒、Embedding 缓存 7 天，使用 Redis DB 2（`LEFIT_AI_REDIS_CACHE_URL`）；未新增 Python 依赖，复用 `redis==8.2.0`。
- 检索缓存 key 仍由 `04 §04.3.2` 定义，缓存基础设施和 TTL 由 `08 §08.2` 定义。

## 项目依赖（阶段 03，2026-12-03）

### Python / AI 服务（`ai-service/pyproject.toml`，`uv.lock`）

| 依赖 | 版本 |
| --- | --- |
| Python | 3.13.2 |
| uv | 0.12.17 |
| FastAPI | 0.165.0 |
| Uvicorn | 0.55.0 |
| Pydantic | 2.14.4 |
| pydantic-settings | 2.16.3 |
| LangGraph | 1.2.25 |
| langchain-core | 1.8.5 |
| langchain-openai | 1.8.5 |
| langgraph-checkpoint-redis | 0.6.0 |
| redis | 8.2.0 |
| httpx | 0.29.0 |
| PyYAML | 6.0.4 |
| pytest | 9.2.0 |
| pytest-asyncio | 1.5.0 |
| Ruff | 0.17.6 |

Redis checkpointer 必须使用带 RediSearch 的 Redis Stack；已用 Docker 镜像 `redis/redis-stack-server:7.2.0-v10` 验证。普通 `redis:7-alpine` 缺少 `FT.INFO`，不能用于本阶段。

### 前端新增依赖（阶段 03）

| 依赖 | 版本 |
| --- | --- |
| markdown-it | 15.0.3 |
| dompurify | 3.5.1 |

### 阶段 03 已执行验证

- `go build ./...`、`go vet ./...`、`go test ./... -count=1` 通过；130 个 Go 测试 PASS。
- `uv run ruff check .` 通过；`uv run pytest` 32 passed、1 skipped；真实 intent 评测 `RUN_REAL_AI_TESTS=1` 单独 1 passed（7 条用例）。
- `npm run typecheck`、`npm run test`（22 个用例）、`npm run lint`、`npm run build` 通过。
- MySQL 8.0.36：迁移 5 → 6 → 5 → 6，`dirty=false`。
- Redis Stack：真实 checkpointer 创建与 `adelete_thread` 清理验证通过。
- 端到端 smoke 使用真实 DeepSeek 完成 general（209/165 token）、3001、标题与 intent 评测 7/7；本地假 OpenAI 兼容服务用于确定性供应商错误（500 → 3003）、断连/停止与慢速并发测试。
- 真实 API 并发上限已验证：同会话第二路 `2015`、同用户第三路 `2015`、流中同 message_id `2018`、断连/完成/主动关闭后名额释放。

## 结论

- Go、Node.js、npm、Python、uv 均已安装且命令可正常执行，阶段 01–03 构建与测试通过。
- MySQL 8.0.36 已通过 Docker `lefit-mysql-dev`（`127.0.0.1:3307`）验证，迁移 5 → 6 → 5 → 6 通过。
- Redis Stack 7.2.0-v10 已通过 Docker `lefit-redis-dev`（`127.0.0.1:6379`）验证，支持 LangGraph Redis checkpointer。
- Docker CLI 与守护进程可用；Docker Hub 直连不可达时可使用镜像站或已缓存镜像。
- 阶段 03 的真实 DeepSeek general、3001、标题与 intent 评测已通过；模型回答质量人工评分与真实长会话摘要未执行。

## 阶段 01–04 返工 A 段（2026-12-03）

> 本节记录文件存储切换到 OSS、检索层切换到 PostgreSQL + pgvector 的 A 段实际版本。

### Go 新增 / 变更依赖（`backend-go/go.mod`）

| 依赖 | 版本 | 验证 |
| --- | --- | --- |
| github.com/aliyun/aliyun-oss-go-sdk | v3.0.2+incompatible | `go list -m`；`go build ./...` |
| github.com/alibabacloud-go/sts-20150401/v2 | v2.1.0 | `go list -m`；STS 策略单测 |
| github.com/alibabacloud-go/darabonba-openapi/v2 | v2.1.13 | `go mod tidy` 解析 |
| github.com/alibabacloud-go/tea | v1.3.13 | `go mod tidy` 解析 |
| github.com/jackc/pgx/v5 | v5.13.0 | `/readyz` PostgreSQL 检查 |
| github.com/stretchr/testify | v1.11.1（由 v1.10.0 升级） | `go test ./...` 通过 |

`go build ./...`、`go vet ./...`、`go test ./... -count=1` 通过（2026-12-03）。OSS/STS 已于 2026-12-03 真实验证：bucket `lefit-photo`（`oss-cn-hangzhou`，ACL private）、STS AssumeRole、临时凭证 PutObject、Confirm 图片信息、签名 URL 有效期、无签名 403、真实删除与 pending 清理均通过；本机验收使用公网 endpoint，部署在 ECS 时应使用内网 endpoint。

### 前端新增依赖（`package.json` / `package-lock.json`）

| 依赖 | 版本 | 验证 |
| --- | --- | --- |
| ali-oss | 6.23.0 | `npm ls ali-oss`；`npm run typecheck` / `build` 通过 |

### Python 新增依赖（`pyproject.toml` / `uv.lock`）

| 依赖 | 版本 | 验证 |
| --- | --- | --- |
| psycopg[binary] | 3.3.9 | `uv sync`；`import psycopg` |
| pgvector（Python 适配器） | 0.5.1 | `uv sync`；`import pgvector` |
| psycopg-pool | 3.3.3 | `uv sync`；连接池显式配置 |
| jieba | 0.42.1 | `uv sync`；`import jieba` |

旧向量库依赖已移除；C 段使用 PostgreSQL + pgvector 与百炼 Embedding。

### PostgreSQL / pgvector 本地验证

| 组件 | 版本 | 验证方式 | 结论 |
| --- | --- | --- | --- |
| PostgreSQL | 16.16（Debian 16.16-1.pgdg12+1） | 临时容器 `pgvector/pgvector:pg16`，`SELECT version()` | 可用 |
| pgvector 扩展 | 0.8.7 | `CREATE EXTENSION vector`；`pg_extension.extversion` | 可用 |
| `/readyz` PostgreSQL 检查 | pgx v5.13.0 | 临时 Go 程序调用 `health.Postgres`：正常返回 ok；`DROP EXTENSION vector` 后返回 `pgvector extension is missing` | 已验证 |

临时容器用于验证；正式本地编排见 `deploy/docker/compose.pg.yaml`，建表脚本见 `ai-service/scripts/pg_schema.py`。

### Nginx

`deploy/nginx/nginx.conf` 已包含 `client_max_body_size 1m`，`/api/` 只接收 JSON，文件由前端直传 OSS。该配置是 A 段最小入口，完整 HTTPS/CSP/SSE/静态缓存由阶段 09 收口。
## 阶段 01–04 返工 C 段（2026-12-03）

| 组件 | 版本 | 验证 |
| --- | --- | --- |
| PostgreSQL | 16.16（Debian 16.16-1.pgdg12+1） | 项目 compose `deploy/docker/compose.pg.yaml`，容器 `lefit-pg`，`127.0.0.1:5432`，`SELECT version()` |
| pgvector 扩展 | 0.8.7 | `CREATE EXTENSION vector`；`pg_extension.extversion`；`\d+ kb_chunks_v1` |
| psycopg | 3.3.9 | `uv sync`；真实连接与查询 |
| psycopg-pool | 3.3.3 | 显式连接池（`min_size=0`、`max_size=PG_POOL_MAX`、`timeout=5`） |
| pgvector（Python 适配器） | 0.5.1 | `register_vector`；真实向量读写 |
| jieba | 0.42.1 | 精确模式分词写入 `text_seg` |
| Embedding | 阿里云百炼 `qwen3.7-text-embedding`，1024 维 | 客户端显式 `dimensions=1024`；真实调用返回 1024 维；34 条评测已通过 |

验证结果：

- `kb_chunks_v1` 真实存在 `vector(1024)`、HNSW `m=16/ef_construction=200`、GIN(tsv) 索引，`\d+` 输出见 C 段交付记录。
- `scripts/pg_schema.py up` 连续执行两次通过；`down`/`up` 成对通过。
- 512 维向量写入被 PostgreSQL 拒绝（`tests/test_postgres_store.py`，真实 PG）。
- `text` 保持原文逐字不变；`text_seg` 为 jieba 精确模式分词；`tsv` 由 `to_tsvector('simple', text_seg)` 生成。
- 稠密检索按 `dense <=> %s`，全文检索按 `ts_rank_cd`，RRF k=60，top5；真实 PG 测试返回的引用片段与原文逐字一致。
- 全仓库旧向量库关键词搜索为空；Python 环境无旧向量库依赖。
- Python 测试 66 passed、6 skipped；真实 PG 集成测试 4 passed；真实知识评测测试 1 passed；Go `build` / `vet` / `test` 通过。
- 评测集 `knowledge-eval-v1` 共 34 条 query（动作、伤病、营养、计划），真实 qwen 结果：Recall@5 **1.0000**、MRR **0.9853**、无结果准确率 **1.0000**；报告见 `docs/knowledge-eval-2026-12-03.md`。
- 原已发布文档的 OSS 对象返回 `NoSuchKey`，无法恢复；已下架旧文档，并用本地 `squat.md` 新建《深蹲动作指南》，完成 STS 直传、确认、索引、发布和全量重建。`kb_chunks_v1` 现有 5 个分块；真实检索 `深蹲时膝盖内扣怎么纠正` 命中 `fa8ac3c2-…:1:1`，无结果 query 返回 0 条。内部读取、确认和签名 URL 均改用 STS `oss:GetObject` 临时凭证。
- OSS 图片复测（2026-12-04）：STS 上传 68B PNG、Confirm（1x1）、签名 URL 读取均成功且内容一致；授权 `oss:DeleteObject` 后，删除临时 `file_id=23` 成功，签名 URL 返回 404，`/readyz` 恢复 200（mysql/oss/postgres 全部 ok）。

## 阶段 06（2026-12-04）

### Python / 图像与视觉依赖（`ai-service/pyproject.toml`、`uv.lock`）

| 依赖 | 版本 | 验证 |
| --- | --- | --- |
| Pillow | 13.0.0 | `uv sync`；真实 JPEG/PNG 解码与 PNG 输出 |
| onnxruntime | 1.32.0 | `uv sync`；加载 `models/u2netp.onnx` 真实推理 |
| numpy | 2.5.5 | onnxruntime 推理输出处理 |
| 视觉模型 | 阿里云百炼 `qwen3-vl-plus` | 真实 DashScope OpenAI 兼容接口；合成苹果图识别为 `food`，70–85 kcal |
| 分割权重 | `u2netp.onnx`（4.4 MiB，SHA256 `309c8469258dda742793dce0ebea8e6dd393174f89934733ecc8b14c76f4ddd8`） | 本地 `models/u2netp.onnx`；不运行时下载 |
| 贴纸渲染版本 | `u2netp-pixel-v1` / `u2netp-cutout-v1` | `style_version` 写入 `files`，切换风格生成独立派生图 |

### Go（阶段 06 新增配置）

| 配置 | 默认值 |
| --- | --- |
| `sticker.worker_enabled` | `true` |
| `sticker.worker_interval` | `2s` |
| `sticker.worker_lease` | `5m` |
| `sticker.retry_base` | `5s` |
| `sticker.max_attempts` | `2` |
| `sticker.timeout` | `60s` |
| `sticker.daily_limit` | `100` |

Python 新增配置：`LEFIT_AI_VISION_API_KEY`、`LEFIT_AI_VISION_MODEL=qwen3-vl-plus`、`LEFIT_AI_STICKER_MODEL_PATH=models/u2netp.onnx`、`LEFIT_AI_STICKER_IDLE_RELEASE_SECONDS=600`。视觉密钥与文本、Embedding 分离。

## 阶段 07 姿态教练（2026-12-04）

| 依赖 / 资产 | 版本 | 验证 |
|---|---|---|
| `@mediapipe/tasks-vision` | 1.3.0（`package.json` 精确锁定） | `npm install --save-exact`；`npm run typecheck` / `build` 通过 |
| PoseLandmarker 模型 | `pose_landmarker_lite.task`，MD5 `04a75ddf7c811ac7a1a4523266dd7d88`，5.6 MB | 下载后放入 `frontend/public/models/`；运行时从本地静态目录加载，不从 CDN 拉取 |
| MediaPipe WASM | 来自 `@mediapipe/tasks-vision@1.3.0` 的 `wasm/` 四个文件 | `npm run pose:assets` 复制到 `frontend/public/models/wasm`；`predev`/`prebuild` 自动执行 |

推理帧率固定为约 15 fps（`INFERENCE_INTERVAL_MS = 66`），处于 07A.2 的 15–20 fps 区间。模型与 WASM 均为本地静态资产；生产环境仍需 HTTPS 才能调用 `getUserMedia`，部署由阶段 09 负责。

## 阶段 09 部署基线（2026-12-05）

### 工具与基础镜像

| 组件 | 固定版本 | 验证 |
|---|---|---|
| Docker Engine | 29.9.3 | `docker version`；镜像构建与 Compose 冒烟 |
| Docker Compose | v5.7.1 | `docker compose config --quiet`；`docker compose up -d --no-build` |
| Go 构建镜像 | `golang:1.27.3-alpine@sha256:fa3d596898d9f126af7c01d14ee7597bab3f39cccf392ef36b69fe77cd681f18` | Go 镜像构建成功 |
| Go 运行镜像 | `alpine:3.21.3@sha256:a8560b36e8b8210634f77d9f7f9efd7ffa463e380b75e2e74aff4511df3ef88c` | 非 root 运行 |
| Node 构建镜像 | `node:24.15.0-alpine@sha256:d1b3b4da11eefd5941e7f0b9cf17783fc99d9c6fc34884a665f40a06dbdfc94f` | 前端镜像构建成功 |
| Python 运行镜像 | `python:3.13.2-slim@sha256:6b3223eb4d93718828223966ad316909c39813dee3ee9395204940500792b740` | AI 镜像构建成功 |
| uv | `ghcr.io/astral-sh/uv:0.12.17@sha256:10787c682e4184e4f290de1171fd4703dc63de99221f10fe1c99002ce7fa9acc` | `uv sync --frozen --no-dev` 成功 |
| Nginx | `nginx:1.27.4-alpine@sha256:4ff102c5d78d254a6f0da062b3cf39eaf07f01eec0927fd21e219d0af8bc0591` | 静态页面、安全头、413、SSE 转发 |
| MySQL | `mysql:8.0.36@sha256:a532724022429812ec797c285c1b540a644c15e248579c6bfdf12a8fbaab4964` | 迁移与管理员初始化 |
| PostgreSQL + pgvector | `pgvector/pgvector:pg16@sha256:484e838076e04939d27d3e176e91c86eea96236126023be8d3059761122e579f` | pgvector 0.8.7；`scripts/pg_schema.py up` 成功 |
| Redis Stack | `redis/redis-stack-server:7.2.0-v10@sha256:e44b2b49d059ee0e404305624d78f920b0f932434f42a0a9b9e7d07053799324` | checkpointer 与检索缓存启动成功 |

### 本阶段构建产物

| 镜像 | 大小 | 运行用户 | 验证 |
|---|---|---|---|
| `lefit-backend:local` | 91.6 MB | `10001:10001` | `/healthz` 200；SIGTERM 退出码 0 |
| `lefit-ai-service:local` | 695 MB | `10001:10001` | `/readyz` 200；贴纸权重启动校验；SIGTERM 退出码 0 |
| `lefit-frontend:local` | 126 MB | Nginx 默认 master/worker | 静态页面 200；安全头与 413 JSON |

Go 构建期模块代理在 Dockerfile 中默认 `https://goproxy.cn,direct`，可用 `--build-arg GOPROXY=...` 覆盖；这是构建网络差异，不改变依赖版本。
