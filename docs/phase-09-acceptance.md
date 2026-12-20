# 阶段 09 验收记录

> 日期：2026-12-05
> 环境：Windows 11 Home China 10.0.26200（x64）、Docker 29.9.3、Docker Compose v5.7.1、Go 1.27.3、Node 24.15.0、Python 3.13.2、uv 0.12.17
> 结论：部署产物、自动化构建与测试、Compose 单机冒烟链路已实际执行并通过；**真实 OSS、真实模型、生产 HTTPS 证书、真实摄像头和长期运行未在本阶段执行**。冒烟环境使用假 OSS 凭据与假模型密钥，不能表述为生产部署成功。

## 1. 本阶段交付物

| 类别 | 文件 |
|---|---|
| 镜像构建 | `deploy/docker/backend.Dockerfile`、`deploy/docker/ai-service.Dockerfile`、`deploy/docker/frontend.Dockerfile`、`.dockerignore` |
| 编排 | `deploy/compose.yaml`、`deploy/.env.example` |
| Nginx | `deploy/nginx/nginx.conf`（本机 HTTP）、`deploy/nginx/nginx.https.conf`（生产 HTTPS 跳转与 HSTS） |
| 文档 | `README.md`、`docs/architecture.md`、`docs/data-model.md`、`docs/sse-events.md`、`docs/error-codes.md`（新增 4008）、`docs/pose-limitations.md`、`docs/compatibility-matrix.md` |
| 启动自检 | Go `health.LogStartup` 接入 `cmd/api`；Python 启动时校验贴纸权重可加载并记录模型配置状态 |

## 2. 已执行的验证

### 2.1 静态检查与自动化测试

| 项目 | 命令 | 结果 |
|---|---|---|
| Go 构建 | `go build ./...` | 通过 |
| Go 静态检查 | `go vet ./...` | 通过 |
| Go 测试 | `go test ./... -count=1` | 通过；26 个测试包 ok，0 FAIL（其余包无测试文件） |
| Python lint | `uv run ruff check .` | 通过 |
| Python 测试 | `uv run python -m pytest` | 125 passed，7 skipped（29.17s） |
| 前端类型检查 | `npm run typecheck` | 通过 |
| 前端测试 | `npm run test` | 11 个测试文件、47 个用例通过 |
| 前端 lint | `npm run lint` | 通过 |
| 前端构建 | `npm run build` | 通过；主 chunk 2,120.34 kB（构建体积警告，未阻断） |

新增部署配置测试：`TestLoadReadsDeploymentListsFromEnv` 验证 `LEFIT_SERVER_ADDR`、`LEFIT_INTERNAL_ADDR`、`LEFIT_SERVER_ALLOWED_ORIGINS`、`LEFIT_SERVER_TRUSTED_PROXIES`、`LEFIT_INTERNAL_ALLOWED_CIDRS`、`LEFIT_KNOWLEDGE_WORKER_ENABLED` 能从环境变量覆盖配置文件，保证 Compose 内部网络配置真实生效。

### 2.2 编排与 Nginx 语法

| 项目 | 命令 | 结果 |
|---|---|---|
| Compose 解析 | `docker compose --env-file <临时值> -f deploy/compose.yaml config --quiet` | 通过 |
| Nginx HTTP | 挂载 `nginx.conf` 执行 `nginx -t` | syntax is ok / test is successful |
| Nginx HTTPS | 生成临时自签证书挂载 `nginx.https.conf` 执行 `nginx -t` | syntax is ok / test is successful |

Compose 渲染确认：仅 `frontend` 发布 `80`/`443`；MySQL、PostgreSQL、Redis、AI 服务与 Go 内部接口均无宿主端口。

### 2.3 镜像构建

| 镜像 | 结果 | 大小 | 运行用户 |
|---|---|---|---|
| `lefit-backend:local` | 构建成功 | 91.6 MB | `10001:10001` |
| `lefit-ai-service:local` | 构建成功 | 695 MB | `10001:10001` |
| `lefit-frontend:local` | 构建成功 | 126 MB | Nginx 默认 |

构建期问题与修复：

- Go 构建容器默认访问 `proxy.golang.org` 失败（本机网络不可达），Dockerfile 改为可覆盖的 `ARG GOPROXY=https://goproxy.cn,direct` 后构建成功。
- AI 镜像首次启动时 ONNX Runtime 因无可写 HOME 打印遥测持久化警告；已为运行用户创建 home 并设置 `HOME=/home/lefit`，重建后无警告。
- 首次冒烟发现 Embedding 密钥缺失会导致 AI 服务启动失败，而示例曾将其标为可选；已改为 Compose 必填并在 README/`.env.example` 说明。

### 2.4 Compose 单机冒烟（2026-12-05 09:58–09:59）

使用临时项目名 `lefit-smoke`、假 OSS 凭据与假模型密钥，端口 `18081/18443`，验证后已 `down -v` 清理。这是**部署链路冒烟**，不是生产依赖验证。基础镜像改为按 digest 固定后重新构建了三个镜像，并用 `lefit-smoke2` 复跑启动、健康检查与管理员登录，结果同样通过。

| 检查 | 结果 |
|---|---|
| 服务启动 | MySQL、PostgreSQL、Redis、AI、Go、Nginx 全部 healthy/running |
| `mysql-migrate` | 两次启动均退出码 0；全部迁移执行成功（重复执行无变更） |
| `pg-init` | 两次启动均退出码 0；`vector` 扩展与 `kb_chunks_v1` 创建成功（幂等） |
| `admin-init` | 两次启动均退出码 0；管理员创建/角色确保成功（幂等） |
| AI `/readyz` | 200：`embedding=ok`、`postgres=ok`、`redis_cache=ok`、`table=kb_chunks_v1` |
| AI 启动自检 | 贴纸权重加载并校验成功；日志记录文本模型名、视觉/Embedding 配置状态，不含密钥 |
| Go 启动自检 | MySQL、Redis、PostgreSQL（含 pgvector）ok；OSS 因假凭据失败并如实记录；`/healthz` 200、`/readyz` 503（`SYSTEM_NOT_READY`） |
| Nginx 静态页 | `/` 200；`Cache-Control: no-cache`；CSP、X-Frame-Options、Referrer-Policy、Permissions-Policy 存在 |
| 网关 413 | 1.5MB 请求返回 JSON `{"code":2008,"error_key":"FILE_TOO_LARGE",...}` 与 HTTP 413 |
| 管理员登录 | `code=0`；`/users/me` 返回 `ADMIN`；`/admin/ping` 返回成功 |
| 角色升级防护 | 注册请求携带 `"role":"ADMIN"` 被忽略，实际角色 `USER`；USER 访问 `/admin/ping` 返回 403 / `AUTH_FORBIDDEN` |
| 姿态规则 | `/pose/rule-configs/current?action_type=squat` 返回 `squat-v1` |
| SSE 链路 | Nginx → Go → Python 返回 `event: error`，`code=3006`、`error_key=AI_ROUTING_FAILED`；`request_id` 与 Nginx `$request_id` 一致；假密钥未产生伪成功回答 |
| 优雅关闭 | `docker stop -t 30` 同时验证 Go 与 Python：退出码 0；Go 日志 `shutting down` / `draining started` / `shutdown complete`；Uvicorn 日志 `Application shutdown complete` |

## 3. 09.6 五类测试分列

| 类别 | 本阶段状态 | 证据 |
|---|---|---|
| 1. 纯函数单测 | 已执行 | Go/Python/前端全量测试；角度、状态机、姿态规则、SSE 解析、RRF、分块等 |
| 2. 接口集成测试 | 部分执行 | 本阶段 Compose 冒烟覆盖迁移、管理员初始化、登录、角色/权限、姿态规则读取；真实 MySQL 的历史集成记录见阶段 01–07 验收文档 |
| 3. 离线模拟测试 | 已执行 | Python fake clients、Go `httptest`、前端 jsdom 用例；真实模型失败路径用假密钥验证为显式错误 |
| 4. 少量真实模型测试 | **本阶段未执行** | 历史阶段记录过真实 DeepSeek、百炼视觉/Embedding 调用（见 `docs/phase-06-acceptance.md`、`docs/phase-07-acceptance.md`、`docs/knowledge-eval-2026-12-03.md`）；本阶段未复跑，不能引用为本次结果 |
| 5. 浏览器联调 | **本阶段未执行** | 历史阶段验证过姿态页面、假设备摄像头推理、SSE 页面等；本次仅用 curl 验证 HTTP/SSE 协议，未开浏览器、未接真实摄像头 |

## 4. 09.6 最终检查对照

| 检查项 | 状态 | 说明 |
|---|---|---|
| 普通用户不能调用管理员接口 | 已执行 | 冒烟中 USER → `/admin/ping` 403；注册伪造 ADMIN 无效 |
| 读取他人资源 | 自动化覆盖 | 阶段 02/03/06/07 的归属测试；本阶段未手工枚举 |
| 五类意图及跨轮切换 | 自动化/历史覆盖 | 路由与评测用例通过；真实模型 intent 评测本阶段未复跑 |
| 图片真实进入视觉模型 | 历史覆盖 | 阶段 06 真实百炼记录；本阶段使用假密钥，未验证真实视觉调用 |
| 贴纸派生失败降级且不进入识别 | 自动化覆盖 | 阶段 06 单测与验收记录 |
| `non_food` 不计入热量 | 自动化覆盖 | 阶段 06 单测与验收记录 |
| 文件直传后 bucket 不可公开读、签名 URL 越权/过期拒绝 | 历史覆盖 | 阶段 04/06 真实 OSS 记录；本阶段未复跑 |
| 无检索结果不编造引用 | 自动化/历史覆盖 | Python 检索与引用测试；真实评测记录 |
| 取消生成前后端一致 | 自动化覆盖 | Go/Python/前端取消用例；本阶段未在浏览器手工复测 |
| 限流 429 | 自动化/历史覆盖 | 应用层限流测试；本阶段网关限流未单独压测 |
| 下架器械/文档不再检索 | 自动化/历史覆盖 | 阶段 02/04 验收记录 |
| 姿态回放/低可见性/重复 seq/结束拒写 | 自动化/历史覆盖 | 阶段 07 测试与真实 MySQL 用例 |
| 伤病冲突计划被拦截 | 自动化覆盖 | 阶段 05 规则测试 |
| 登录、器械、聊天、打卡、姿态页面基础前端测试 | 自动化覆盖 | 前端 47 个用例通过；本阶段未开浏览器 |

## 5. 已验证 / 未验证

已验证：

- 三个镜像可从仓库内容构建，Go/Python 运行用户为 `10001:10001`，主进程使用 exec 形式入口；Dockerfile 的基础镜像均按已验证 digest 固定。
- Compose 依赖顺序与健康检查可完成迁移、pgvector 初始化、管理员初始化后再启动 API/前端。
- Go/Python 启动自检会如实记录依赖状态；AI 贴纸权重缺失/不可加载会启动失败。
- Nginx 静态托管、安全响应头、无缓存 `index.html`、1MB 限制 JSON 413、SSE 无缓冲转发。
- 管理员登录、USER 角色限制、姿态规则读取、SSE 错误事件与 request_id 贯通。
- Go 与 Python 容器收到 SIGTERM 后优雅退出，退出码 0。

未验证（不得表述为成功）：

- 生产 HTTPS 的真实证书、域名、浏览器摄像头授权与 MediaPipe 真实动作视频。
- 真实 OSS 直传、确认、签名 URL 读取与 bucket 私有性（历史阶段做过，本阶段未复跑）。
- 真实 DeepSeek / 百炼视觉 / Embedding 调用与检索评测（本阶段未复跑）。
- 完整五类 Agent 的真实模型回答、真实食物图片识别、真实贴纸派生图效果。
- 长期运行、并发压力、限流阈值实测、磁盘容量与备份恢复。

## 6. 已知限制与部署提示

- `deploy/.env` 中 Embedding 密钥缺失会导致 AI 服务启动失败；视觉密钥缺失只影响图片识别，会明确报错。
- 生产必须使用 `nginx.https.conf` 并设置 `PUBLIC_ORIGIN=https://...`、`LEFIT_SERVER_ENV=prod`、`LEFIT_AUTH_COOKIE_SECURE=true`；四者必须同步修改。
- 非阿里云环境必须把 OSS endpoint 改为公网地址，否则 `/readyz` 与上传校验无法通过。
- Go `/readyz` 的 OSS 检查会写入并删除临时对象；Compose 健康检查使用 `/healthz`，避免周期性写入。
- 镜像标签/摘要见 `docs/compatibility-matrix.md`；升级基础镜像必须重跑本文件 2.1–2.4 的验证。

## 7. 追溯矩阵检查

已对照 `v2-需求追溯矩阵.md` 检查本阶段落点：

- §2 技术栈 → `09 §09.1`（镜像、Compose、OSS 边界）；版本记录在 `docs/compatibility-matrix.md`。
- §15 生产化部署 → `09 §09.1–§09.5`；Nginx、容器、停止语义与启动顺序均已落文件。
- §16 注释与文档 → `09 §09.5`；本阶段补齐架构、数据模型、SSE、姿态局限与 README。
- §17 分期、测试与交付 → `09 §09.6`；五类测试在本文件分列。
- 错误码表新增 `4008 SYSTEM_RATE_LIMITED`（Nginx 入口限流），已登记 `docs/error-codes.md`。

未发现需要修改提示词归属的断链；本次未修改项目提示词文件。