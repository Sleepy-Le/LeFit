# LeFit

[本机测试与 lefit.cyou 服务器 Git 部署指南](docs/git-deploy.md)

## 阶段 25 · 公开注册上线准备

先查[阶段 25 验收与未决项](docs/phase-25-acceptance.md)和[公开站点运行手册](docs/public-site-runbook.md)。保留公开注册。当前 MySQL 000024、PG v1，隐私政策版本 2026-12-19.25，旧版本需重新阅读确认，不会自动开启分项授权。正式环境需要独立运行角色、HTTPS 域名和外部归档作业。

在 deploy 下运行 `python preflight.py` 检查示例缺项，默认返回非零且不打印配置值。运行 `node --test log-archive.test.mjs` 复测归档。Windows 已安装 Nginx 和 OpenSSL 时运行 `python test_gateway.py` 在回环验证两套入口。须使用隔离环境，以上检查不执行实际部署。

## 阶段 22 分项授权与照片

先备份，配套更新前端、Go 和 Python。在 backend-go 对目标开发库执行 `uv run --no-project --env-file ../.env -- go run ./cmd/migrate up` 至 MySQL 000022。PG 表不变。公开注册保留，旧账号重新阅读隐私政策，功能用途默认关闭。在「分项授权」选择用途，长期记忆仍可另行清空。生产的 `LEFIT_PRIVACY_PROCESSORS` 留空时不开放外部用途。开发环境仅用合成资料和隔离服务。详见[验收及恢复](docs/phase-22-acceptance.md)、[数据清单](docs/privacy-data-map.md)和[影响评估](docs/privacy-impact-assessment.md)。

健身助手项目。已接续桌面今日工作区，阶段 20 增加公开注册确认、法律与帮助和操作前风险提示。功能包括账号与档案、器械、五类 Agent 聊天、私有知识库、饮食识别与 DIY 打卡、浏览器本地姿态教练、每日状态和运行治理。

## 阶段 21 公开注册和资源保护

访客仍可从登录页进入「立即注册」。用户名 3–32 个字符，邮箱最多 191 个字符，密码至少 8 个字符且 UTF-8 编码不超过 72 字节。提交时需完成阶段 20 三项确认。限流后等倒计时结束再手动提交，刷新后重填密码并重新确认。登录、注册和聊天遇到 429 都不会自动重发。共享网络下默认每个出口每小时有 3 次注册尝试。

本地直连默认不信任代理头。Compose 仅信固定 Nginx 地址，修改网络时同步调整代理和 AI 内部来源。浏览器地址必须与允许的来源精确一致，刷新和退出需提供来源。公网 HTTPS 须设置 `LEFIT_SERVER_ENV=prod`、`LEFIT_AUTH_COOKIE_SECURE=true` 和不带尾斜杠的 `PUBLIC_ORIGIN`。MySQL 仍为 000021，PG v1 无变化。详见[限额、代理、隔离验收和回退](docs/phase-21-acceptance.md)与[错误码](docs/error-codes.md)。

## 桌面端从这里开始

用 USER 登录后进入「今日」。第一次可填八项必要资料，选填内容以后再补。点击日期可回看历史，点「今天」恢复跟随上海日期。

- 在「饮食与手帐」选食物照、核对份量后确认。生活照从日页内添加。保存手帐后可以从月历回看。
- 在「AI 助手」生成并采纳计划，在「训练周历」确认排期。训练时从动作进入姿态教练，核对报告后导入。相机被拒绝时可返回动作手填。
- 在「器械库」按肌群筛选并查找关联动作。在已保存手帐、器械详情、完整有评分的姿态报告或周历待确认差异点「追问 AI」。发送后可原地返回，调整仍需在周历确认。

阶段 19 使用 MySQL 000020 和 PG v1。服务端及桌面端应配套更新。参见[验收和复跑命令](docs/phase-19-acceptance.md)、[五项需求追溯](docs/phase-19-traceability.md)和[接口说明](docs/phase-19-api.md)。

## 阶段 20 · 公开注册和站点资料

先备份，使用匹配的 Go 和前端版本。配置测试库后，在 backend-go 运行 `uv run --no-project --env-file ../.env -- go run ./cmd/migrate up` 至 MySQL 000021，PG 保持 v1。新注册必须分别确认协议、已阅读隐私政策和成年声明。仍开放普通 USER 注册，无邀请或手机要求。旧用户登录后只补缺失版本，可拒绝并退出。详情见[接口及复验](docs/phase-20-acceptance.md)。

访客从登录页底部「法律与帮助」进入 `/legal`，也可直接访问 `/legal/terms`、`/legal/privacy`、`/legal/sensitive`、`/legal/ai`、`/legal/safety`。注册页「查看」可就地阅读，Esc 返回。30 分钟内同标签页刷新恢复用户名、邮箱，密码和勾选需重填。进入用户首页后页脚仍可查看文件或联系运营者。

本地 Go、AI 和 Compose 统一读取根目录 `.env`，生产 Compose 通过 --env-file 读取根目录 `.env.production.example`。仅填写有权披露且已核实的信息。每次更改需重启或重建后端，检查启动日志中的 `LEFIT_SITE_` 字段名和 `GET /api/v1/public/site`。不要把私钥、内部地址、HTML 或脚本填入公开项。

| 环境变量 | 取值与自检 |
|---|---|
| `LEFIT_SITE_OPERATOR` | 运营者公开名称，纯文本。缺失或格式不符时记录警告 |
| `LEFIT_SITE_EMAIL` | 有人值守的公开邮箱。用于条款解释、投诉、举报、申诉和隐私请求。上线前实测收发并确认人工答复目标 |
| `LEFIT_SITE_ICP` | 真实完整 ICP 备案号，含属地和站点后缀。链接固定指向工信部。当前未提供，不填演示值 |
| `LEFIT_SITE_SECURITY_NUMBER`、`LEFIT_SITE_SECURITY_URL`、`LEFIT_SITE_SECURITY_ICON` | 公安备案预留，默认三项都留空。完整时仅接受属地加“公网安备”、14 位数字和“号”，查询地址须为 `https://beian.mps.gov.cn/#/query/webSearch?code=` 加同一串数字，图标仅接受 `/record.png` 本地图标。正式使用前核实要求和素材。任一缺失或不符整组隐藏 |

启动告警不阻断本地开发。生产使用前须核实运营信息、联系渠道、服务商与保存规则等[待办](docs/phase-20-acceptance.md#运营核对)。管理员核实未成年人误用后，进入「用户管理」禁用该账号，另行核查在途处理和既有数据，按反馈渠道处理纠正或申诉。

## 功能范围与 MVP 简化

- 角色只有 `USER` 与 `ADMIN`；管理员通过环境变量初始化，公开注册只能创建 USER。
- 用户端：健身档案与身体指标趋势、器械库、AI 聊天（general / training_plan / nutrition / exercise_guide / risk_check）、训练计划采纳、今日训练与逐组记录、饮食拍照、选图识别、手动录入、更正与删除、姿态训练与报告、个人训练档案聚合页。
- 管理端：用户启停、器械与分类、知识文档与索引任务、姿态规则版本发布。
- 两条视觉链路严格分离：
  - 姿态：浏览器本地 MediaPipe 推理，视频帧不上传；规则由前端纯函数执行。
  - 食物/物品：原图经 STS 直传 OSS，Python 经鉴权的 Go 内部接口读取原图并交给视觉模型；打卡贴纸由 Python 本地 ONNX 派生，只用于展示。
- MVP 简化：姿态仅支持深蹲、俯卧撑、平板支撑；贴纸使用轻量 `u2netp` 量级权重（约 4.6MB），细长物/透明物边缘质量有限；知识库全文检索使用 PostgreSQL `ts_rank_cd`，不是严格意义的 BM25。
- 已知限制：`docs/pose-limitations.md`、`docs/phase-09-acceptance.md`。

## 目录

```text
backend-go/    Go API（Gin + GORM + MySQL；公开 :8080，内部 :8081）
ai-service/    Python AI 服务（FastAPI + LangGraph + PostgreSQL/pgvector + Redis checkpointer）
frontend/      Vue 3 + Vite + TypeScript
deploy/        Docker 镜像、Compose 编排、Nginx 配置
docs/          架构、数据模型、SSE、错误码、兼容性矩阵、阶段验收
```

## 环境要求

本地开发与容器部署的共同要求：

- Go 1.27.3、Node 24.15.0 / npm 11.12.1、Python 3.13 + uv（本项目验证使用 uv 0.12.17）。
- MySQL 8.0.36；PostgreSQL 16 + pgvector；Redis Stack 7.x（`langgraph-checkpoint-redis` 需要 RediSearch）。
- 阿里云 OSS 私有 bucket、RAM 子账号（STS AssumeRole）；bucket 不得公开读或开启静态网站托管。Bucket CORS 只放行实际来源（本机 Docker 为 `http://localhost`，Vite 为 `http://localhost:5173`，生产为 `PUBLIC_ORIGIN`）。允许 `PUT`/`POST`/`GET`/`HEAD`，暴露 `ETag` 和 `x-oss-request-id`，以支持浏览器分片上传。
- 文本模型：DeepSeek 兼容的 OpenAI Chat Completions 接口；视觉与 Embedding：阿里云百炼兼容接口（模型名可配置）。
- 容器部署需要 Docker Engine 与 Docker Compose v2+（本机验证使用 Docker 29.9.3 / Compose v5.7.1）。

版本与验证日期见 `docs/compatibility-matrix.md`。

## 快速启动（Docker Compose，推荐）

Compose 是单机部署基线：只有 Nginx 发布 `80`/`443`；MySQL、Redis、PostgreSQL、Python 与 Go 内部接口都不发布宿主端口。`docker compose up -d` 会先执行一次性迁移、pgvector 表初始化和管理员初始化，再启动 API、AI 与前端。

```powershell
if (-not (Test-Path .env)) { Copy-Item .env.example .env }
```

编辑根目录 `.env`，至少填写：

```text
MYSQL_ROOT_PASSWORD / MYSQL_PASSWORD
POSTGRES_PASSWORD
LEFIT_AUTH_JWT_SECRET（≥32 字符）
LEFIT_AI_INTERNAL_SECRET（≥32 字符）
ADMIN_PASSWORD（16–72 字节）
DEEPSEEK_API_KEY
LEFIT_AI_EMBEDDING_API_KEY
LEFIT_OSS_ENDPOINT / LEFIT_OSS_PUBLIC_ENDPOINT / LEFIT_OSS_REGION
LEFIT_OSS_BUCKET / LEFIT_OSS_STS_ROLE_ARN
LEFIT_OSS_ACCESS_KEY_ID / LEFIT_OSS_ACCESS_KEY_SECRET
```

`LEFIT_AI_EMBEDDING_API_KEY` 缺失时 AI 服务会启动失败（不写入半成品索引）。`LEFIT_AI_VISION_API_KEY` 可留空启动，但食物/物品图片识别会返回明确的配置缺失错误，不会伪造识别结果。

```powershell
docker compose --env-file .env -f deploy/compose.yaml up -d --build
docker compose --env-file .env -f deploy/compose.yaml ps
```

首次构建会拉取固定版本的基础镜像。若网络无法直连 Docker Hub，请配置镜像加速器后重试；不要改用 `latest`。

一次性服务与启动顺序：

1. `mysql-migrate`：执行全部 up 迁移；失败则 `admin-init` 与 `backend-go` 不会启动。
2. `admin-init`：仅创建新管理员。已有单一 ADMIN 角色时保持原凭据，同名普通用户会阻断初始化。
3. `pg-init` 创建 `vector` 扩展、公共表 `kb_chunks_v1`、私有表 `personal_memory_v1` 及索引和隔离策略。
4. `ai-service`：启动自检（PG、Redis、贴纸权重、模型配置），健康后启动 `backend-go`。
5. `backend-go`：MySQL/Redis/PG/OSS 启动自检；`/healthz` 通过后启动 `frontend`。

检查初始化结果：

```powershell
docker compose --env-file .env -f deploy/compose.yaml logs mysql-migrate
docker compose --env-file .env -f deploy/compose.yaml logs admin-init
docker compose --env-file .env -f deploy/compose.yaml logs pg-init
docker compose --env-file .env -f deploy/compose.yaml logs -f backend-go
```

打开 `http://localhost`。管理员账号为 根目录 `.env` 中的 `ADMIN_USERNAME` / `ADMIN_PASSWORD`；普通用户可自行注册。`http://localhost` 被浏览器视为安全上下文，本机验证摄像头不需要证书。

本机端口冲突时：`443` 被占用可把 根目录 `.env` 的 `LEFIT_HTTPS_PORT` 改为 `18443` 等空闲端口；`80` 被占用则同时把 `LEFIT_HTTP_PORT` 改为 `18081`，并把 `PUBLIC_ORIGIN` 改成 `http://localhost:18081`（两者必须一致）。

停止（保留数据卷）：

```powershell
docker compose --env-file .env -f deploy/compose.yaml down
```

### 生产 HTTPS

服务器使用[Git 部署指南](docs/git-deploy.md)，核对[运行手册](docs/public-site-runbook.md)。主域名 lefit.cyou 已配置。非 localhost 的摄像头必须使用 HTTPS。将证书放到：

```text
deploy/nginx/certs/fullchain.pem
deploy/nginx/certs/privkey.pem
```

通过安全通道把根目录 `.env.production.example` 上传到服务器仓库根目录，同名保存。它包含真实密钥，禁止提交 Git。已有环境先核对卷和账号并备份。首次部署和每次 Git 更新后均在仓库根目录执行以下原生命令。

```bash
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml config --quiet
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml up -d --build
docker compose --env-file .env.production.example -f deploy/compose.yaml -f deploy/compose.public.yaml ps -a
```

生产叠加配置中的 mysql-grants、pg-grants 在迁移完成后初始化应用权限，成功退出属正常。更新前手动备份并在干净的 master 分支执行 `git pull --ff-only origin master`。证书命名、检查、备份和回退见[部署指南](docs/git-deploy.md)。

`nginx.https.conf` 将 80 端口 301 跳转到 HTTPS，启用 TLS 1.2/1.3 与 HSTS，并为 MediaPipe 放开 CSP 的 `wasm-unsafe-eval`。`PUBLIC_ORIGIN` 必须是精确来源、不能带末尾斜杠或通配符。

## 配置说明

- 根目录 `.env` 用于本地，`.env.production.example` 含实际生产密钥，两者均禁止提交。
- `.env.example` 只含变量名、说明与占位符；不要提交真实密钥、密码或证书。
- 必填项在 Compose 中使用 `:?` 强制校验，缺失时 `docker compose up` 直接失败，不会带默认密钥启动。
- 容器内主机名固定：`mysql`、`postgres`、`redis`、`ai-service`、`backend-go`。Go 公开监听 `:8080`、内部监听 `:8081`；Python 与 Go 内部接口只在 `172.28.0.0/16` 容器网络可达。
- 生产环境必须设置 `LEFIT_SERVER_ENV=prod` 与 `LEFIT_AUTH_COOKIE_SECURE=true`；`allowed_origins` 由 `PUBLIC_ORIGIN` 注入。
- 管理员凭据只来自环境变量；登录页与 README 不展示密码。

仅在本地手动重新执行一次性服务（均为幂等）：

```powershell
docker compose --env-file .env -f deploy/compose.yaml run --rm mysql-migrate
docker compose --env-file .env -f deploy/compose.yaml run --rm pg-init
docker compose --env-file .env -f deploy/compose.yaml run --rm admin-init
```

## 本地开发启动

1. 准备 MySQL、Redis Stack、PostgreSQL 16 + pgvector 与 OSS 参数。Go 默认连接 `redis://127.0.0.1:6379/1`；Python 直接读取根目录 `.env`。以下每个命令块从仓库根目录开始。

Go 必填：

```text
LEFIT_DATABASE_DSN
LEFIT_AUTH_JWT_SECRET
LEFIT_AI_INTERNAL_SECRET
LEFIT_REDIS_URL
LEFIT_OSS_ENDPOINT
LEFIT_OSS_PUBLIC_ENDPOINT
LEFIT_OSS_REGION
LEFIT_OSS_BUCKET
LEFIT_OSS_STS_ROLE_ARN
LEFIT_OSS_ACCESS_KEY_ID
LEFIT_OSS_ACCESS_KEY_SECRET
```

Python 必填：

```text
DEEPSEEK_API_KEY
LEFIT_AI_INTERNAL_SECRET
LEFIT_AI_EMBEDDING_API_KEY
LEFIT_PG_DSN
LEFIT_AI_VISION_API_KEY
```

2. 执行 MySQL 迁移：

```powershell
cd backend-go
uv run --no-project --env-file ../.env -- go run ./cmd/migrate up
```

3. 创建管理员（凭据仅来自环境变量）：

```powershell
cd backend-go
uv run --no-project --env-file ../.env -- go run ./cmd/adminseed
```

4. 启动 PostgreSQL 并初始化检索表：

```powershell
docker compose --env-file .env -f deploy/docker/compose.pg.yaml up -d

cd ai-service
uv run --env-file ../.env python scripts/pg_schema.py up --table-version v1
```

5. 启动 Python AI 服务：

```powershell
cd ai-service
uv sync
uv run uvicorn app.main:create_app --factory --host 127.0.0.1 --port 8090
```

6. 启动 Go API（公开 `:8080`，内部 `:8081`）：

```powershell
cd backend-go
uv run --no-project --env-file ../.env -- go run ./cmd/api
```

7. 启动前端：

```powershell
cd frontend
npm.cmd ci
npm.cmd run dev
```

前端默认 `http://localhost:5173`，`/api` 代理到 `http://127.0.0.1:8080`。

## 模型与静态资源

| 资源 | 位置 | 版本/校验 |
|---|---|---|
| 姿态模型 | `frontend/public/models/pose_landmarker_lite.task` | 5,777,746 字节；SHA-256 `59929e1d1ee95287735ddd833b19cf4ac46d29bc7afddbbf6753c459690d574a` |
| MediaPipe WASM | `frontend/public/models/wasm/` | 由 `npm run pose:assets` 从固定版本 `@mediapipe/tasks-vision@1.3.0` 复制；不提交、构建时生成 |
| 贴纸分割权重 | `ai-service/models/u2netp.onnx` | 4,574,861 字节；SHA-256 `309c8469258dda742793dce0ebea8e6dd393174f89934733ecc8b14c76f4ddd8` |

- 模型随前端/镜像本地提供，运行时不得联网下载；AI 镜像启动时校验贴纸权重存在且可加载。
- 贴纸权重为项目随仓库提供的 `u2netp`（U²-Net portable）轻量分割权重（PyTorch 导出的 ONNX），构建与运行均不联网下载；交付前按上方 SHA-256 校验。
- 更换贴纸权重必须同时升级 `style_version`（`u2netp-pixel-v1` / `u2netp-cutout-v1` 或新版本），不能原地替换导致历史派生图不可复现。
- 摄像头需要 HTTPS（生产）或 localhost（本机）；MediaPipe 失败时回退 CPU delegate。

## 有依据的聊天与调课预览（阶段 18）

以 USER 登录，打开「AI 助手 → 新建会话」，选示例或直接问“我上周实际完成了几组？”。回答下方「本轮依据」可以回到个人记录。「公共知识库引用」显示实际命中的分块。明确的个人统计、姿态回顾和调课预览无需生成模型。长期偏好仍需单独授权。

修改训练安排前先在首页核对今日时间与器械，在聊天查看预览，点「去周历核对差异」。只有在周历接受建议才改排程。沿用 MySQL 000020 和原 PG 两表。先更新 Go 的内部接口和历史读取，再更新 Python 与前端。见[验收和版本兼容说明](docs/phase-18-acceptance.md)。

## 长期记忆（阶段 17）

先将 MySQL 迁至 000020。在 ai-service 目录执行 `uv run --env-file ../.env python scripts/pg_schema.py up`，现有 PG 卷也要执行一次。已初始化公共知识库的环境可以只执行 `uv run --env-file ../.env python scripts/pg_schema.py memory-up`。Compose 的 pg-init 使用同一个 up 入口。

登录用户端打开「长期记忆」，阅读说明后点「同意并开启」。选择日期保存日摘要、截至当天的七日摘要或本人主动输入的训练偏好和反馈。等待状态变为「可检索」，在「AI 助手」问“最近总说没空的原因有哪些”。关闭后停止检索并清除派生索引，原列表可单独清空。日常聊天和训练无需开启。见[阶段 17 验收与复验](docs/phase-17-acceptance.md)。

## 训练周历（阶段 16）

先将 MySQL 迁移到 000019。登录后进入「训练周历」，或在已采纳的聊天计划卡片点「加入周历」。选定一份计划、起始日期及每周训练日，确认排期。在首页填写今天的状态后回到周历，检查调整依据与差异。本人确认后才会变更安排。点击「按当前版本开始」进入逐组记录。开始前可撤销最近一次可撤销变更，结束周期保留历史训练。详见[阶段 16 验收](docs/phase-16-acceptance.md)。

## 每日状态（阶段 15）

MySQL 迁移到 000018 后，登录用户端，在「首页 → 今日概览」查看饮食、训练、姿态与问卷。可跳过问卷或按日期补填、更正。已有食物打卡时，可在表单底部声明饮食记录是否完整。近 7 天与前 7 天以所选上海日期为准。规则在 Go 本地运行，不自动调整训练计划。详见[阶段 15 验收和接口](docs/phase-15-acceptance.md)。

## 姿态教练（阶段 07、14）

- MySQL 升级至 000017 后，从「今日训练」选择已发布且配置姿态码的标准动作，点「姿态教练 → 开始训练 → 开启相机」。报告中逐组核对后再确认导入。手填组默认保留，姿态报告本身不增加训练次数。
- 顶栏「姿态教练」保留独立训练。暂停、隐藏、离开或关闭页面释放相机和语音。未同步批次只保存在当前页面，断网时请勿刷新，恢复网络后重试结束。详见[阶段 14 验收](docs/phase-14-acceptance.md)。

- 规则阈值来自 `pose_rule_configs` 已发布版本（种子 `squat-v1`、`pushup-v1`、`plank-v1`）；前端是规则唯一执行者，后端只做状态校验、幂等、聚合与报告。
- 管理端 `/admin/pose-rules` 维护草稿与发布；已发布版本不可修改。阈值调整必须同步纯函数测试期望值。
- 姿态会话使用普通 JSON 接口，不使用 SSE；视频帧不上传、不落盘。停止或页面隐藏时释放摄像头轨道与推理器。
- 超时会话（60 分钟）由 Go worker 结束并生成 `degraded` 报告；AI 点评不可用时仍保存统计与质量分。
- 规则与局限详见 `docs/pose-limitations.md`。

## 健康检查与故障排查

- Go：`/healthz` 仅表示进程存活；`/readyz` 依次检查 MySQL、Redis、PostgreSQL（含 `pgvector` 扩展）与 OSS bucket 可写性。OSS 探针会写入并删除一个临时对象，不要高频调用。
- Python：`/healthz` 存活；`/readyz` 检查 PostgreSQL、检索表与 Redis 缓存，并返回当前表版本。
- Compose 健康检查使用 Go `/healthz`（避免周期性 OSS 写入）；AI 使用 `/readyz`；数据库使用各自原生命令。
- 启动自检日志只记录依赖名与结果，不记录 DSN、bucket、object key 或密钥。
- 优雅关闭：Go drain timeout 15s、HTTP shutdown 10s、worker 5s；Compose `stop_grace_period` 为 30s，大于应用预算。镜像主进程使用 exec 形式 `ENTRYPOINT`，信号能到达应用。
- 常用诊断：

```powershell
docker compose --env-file .env -f deploy/compose.yaml ps
docker compose --env-file .env -f deploy/compose.yaml logs -f backend-go
docker compose --env-file .env -f deploy/compose.yaml logs -f ai-service
docker compose --env-file .env -f deploy/compose.yaml exec mysql mysqladmin ping -uroot -p
docker compose --env-file .env -f deploy/compose.yaml exec postgres pg_isready
docker compose --env-file .env -f deploy/compose.yaml exec redis redis-cli ping
```

`/readyz` 返回失败时，先看对应依赖容器健康状态；不要通过跳过校验、关闭鉴权或改公开 bucket 绕过。

## 测试、构建与验证

五类测试分开记录，不能混为“全部通过”：

1. **纯函数单测**：角度、状态机、姿态规则、RRF 融合、SSE 解析、分块、缓存键。
2. **接口集成测试**：鉴权、归属、迁移、错误码、关键业务状态；需要真实 MySQL/PG 的用例单独标注。
3. **离线模拟测试**：固定模型响应与上游失败分支（Python fake clients、Go `httptest`）。
4. **少量真实模型测试**：需要真实 API Key，单独记录模型、时间与结果。
5. **浏览器联调**：摄像头、语音、SSE、页面交互。

```powershell
cd backend-go
go build ./...
go vet ./...
go test ./... -count=1
```

```powershell
cd ai-service
uv run ruff check .
uv run python -m pytest
```

```powershell
cd frontend
npm.cmd run typecheck
npm.cmd run test
npm.cmd run lint
npm.cmd run build
```

真实 PostgreSQL 集成测试（需要 `LEFIT_PG_DSN`）：

```powershell
cd ai-service
$env:RUN_REAL_PG_TESTS = "1"
uv run python -m pytest tests/test_postgres_store.py
```

真实检索评测（需要 PostgreSQL、百炼 Embedding 密钥）：

```powershell
cd ai-service
$env:RUN_KNOWLEDGE_EVAL = "1"
uv run python -m pytest tests/evals/test_knowledge_eval.py
uv run python tests/evals/knowledge_eval.py --table-version eval_v1 --report ../docs/knowledge-eval-2026-12-03.md
```

真实模型 intent 评测（需要 根目录 `.env` 中的真实密钥）：

```powershell
cd ai-service
$env:RUN_REAL_AI_TESTS = "1"
uv run python -m pytest tests/test_intent_eval.py
```

### 本阶段（2026-12-05）已执行结果

| 项目 | 结果 |
|---|---|
| `docker compose config` | 通过（临时环境值校验；未使用真实密钥） |
| Go `go build ./...` / `go vet ./...` / `go test ./... -count=1` | 通过；26 个测试包 ok，0 FAIL（其余包无测试文件） |
| Python `ruff check .` / `pytest` | 通过；125 passed，7 skipped |
| 前端 `typecheck` / `test` / `lint` / `build` | 通过；11 个测试文件、47 个用例；主 chunk 2,120.34 kB（构建警告） |
| 三个镜像构建 | 成功：backend 91.6 MB、AI 695 MB、frontend 126 MB；Go/Python 以非 root `10001` 运行 |
| Compose 单机冒烟（假 OSS/假模型密钥） | 全服务 healthy；迁移、pg-init、管理员初始化退出码 0；管理员登录、USER 角色限制、姿态规则读取、SSE 错误与 request_id、SIGTERM 优雅关闭均通过 |
| 真实 OSS、真实模型、生产 HTTPS、真实摄像头、长期运行 | 未在本阶段执行，见验收文档 |

## 全量重建检索索引

旧向量不可复用；需要按顺序执行：

```powershell
cd ai-service
uv run --env-file ../.env python scripts/pg_schema.py down --table-version v1
uv run --env-file ../.env python scripts/pg_schema.py up --table-version v1

cd ../backend-go
go run ./cmd/reindexknowledge
```

保持 `cmd/api` 运行（worker 会重新领取 pending 任务）。全量重建需要有效的 `LEFIT_AI_EMBEDDING_API_KEY` 与可读取的文档对象。

## 文档

- `docs/architecture.md`：运行拓扑、两条视觉链路、贴纸派生、上传/签名 URL、聊天 request_id 链路、姿态链路。
- `docs/data-model.md`：MySQL 表/关键字段/索引、PostgreSQL 检索表、Redis DB 划分。
- `docs/sse-events.md`：SSE 事件表、顺序、幂等与取消语义。
- `docs/error-codes.md`：统一响应与全部 `code` / `error_key`。
- `docs/pose-limitations.md`：姿态规则、视角限制与已知误差。
- `docs/compatibility-matrix.md`：工具链、依赖版本与验证日期。
- [阶段 13 验收与接口示例](docs/phase-13-acceptance.md) 需要 MySQL 迁移 000016。用户从「今日训练」选择已采纳计划中的周期周和训练日，或点「无计划开始」。保存每组后可暂停和恢复，结束后可在首页、档案和手帐回看。无需摄像头。
- [阶段 12 验收与接口示例](docs/phase-12-acceptance.md) 需要 MySQL 迁移 000015。在 backend-go 目录为隔离库设置 LEFIT_DATABASE_DSN 后，可用 `go run ./cmd/catalog` 预览旧肌群映射，`go run ./cmd/catalog -apply -seed` 写入映射并导入未发布教学草稿。管理端「器械管理 → 标准动作」维护动作，「新建器械」关联资料，用户端「器械库」按肌群、别名和分类检索。
- [阶段 11 验收与接口示例](docs/phase-11-acceptance.md)（需 MySQL 迁移 000014）。桌面端进入「饮食打卡与手帐」，顶部记饮食，右栏记生活，编辑后点「保存手帐」。AI 润色可选，默认使用本地模板。
- [阶段 10 验收与接口示例](docs/phase-10-acceptance.md)（饮食打卡需 MySQL 迁移 000013）。
- `docs/phase-09-acceptance.md`：阶段 09 最终验收记录（已验证/未验证）。
- 阶段 01–07 验收记录：`docs/phase-0*-acceptance.md`、`docs/d1-acceptance-2026-12-04.md`。

## 约定

- 访问令牌只保存在前端内存；刷新令牌在 HttpOnly Cookie 中轮换。
- 普通请求使用 Axios；聊天流使用 `fetch` + `AbortController`，不使用 `EventSource`。
- 统一响应为 `{code, error_key, message, data, request_id}`，见 `docs/error-codes.md`。
- 文件上传由前端直传 OSS；Go 只签发临时凭证、校验对象、签发短时读取 URL，不中转文件字节。
- 知识检索使用 PostgreSQL + pgvector；全文排序使用原生 `ts_rank_cd`，不引入外部全文评分库。
- 知识库引用只来自检索返回值；模型不得生成 `chunk_id`、文档名或来源链接。
- 未开放能力明确返回 `AI_CAPABILITY_NOT_AVAILABLE`（`code=3001`），不回退为 general。
- 不提交 `.env`、`.env.production.example`、真实密码、模型密钥、证书或数据库凭据。

## 阶段 24 隐私与安全

适用 MySQL 000024。保留公开注册。Go、Python 和 Vue 配套更新，隐私政策版本为 2026-12-19.24，原分项用途告知仍为 2026-12-18.22。配置 LEFIT_SITE_EMAIL 和实际公布的 LEFIT_SITE_FEEDBACK。登录后由「隐私与安全」查阅、申请、管理下载和注销。先阅读[验收及接口](docs/phase-24-acceptance.md)、[数据清单](docs/privacy-data-map.md)和[操作手册](docs/phase-24-operations.md)。注销会物理删除账号，无法通过降级恢复。
