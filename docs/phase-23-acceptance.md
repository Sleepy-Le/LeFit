# 阶段 23 验收记录 · AI 标识、内容审核与运动安全

2026-12-18，Windows 本地，按[共同要求](ai-prompts/compliance.md)与[本批任务书](ai-prompts/23-ai-safety.md)执行。当前目录没有 Git 元数据，以下按文件及行为记录。保留公开注册、既有同意与撤回、行为限流、个人数据归属校验和手动路径。未修改真实环境文件，未操作真实账号、云资源或生产库，未发布。

## 结论与前提

| 编号 | 预期 | 状态与实测边界 |
| --- | --- | --- |
| 23A | 一般知识可回答，危险信号优先，伤病与医嘱不能由模型解除 | **实测通过**。运行本地规则、路由、专业图回归与服务端写入校验。模型、识图、恶意候选和故障注入为**仅模拟通过**。 |
| 23B | 最后一段或仅卡片有问题时，未审正文不进入客户端与存储 | **实测通过**。下列合成样例的原始 SSE、浏览器 DOM、刷新和 SQL 检查均未发现测试标记。超时及审核器异常为**仅模拟通过**。 |
| 23C | 邻近标识、复制、反馈、确认、停用及保留手动能力 | **实测通过**。实测两种视口、真实浏览器与本机隔离 MySQL。姿态和识图页面数据、剪贴板事件、反馈收件地址为测试件。系统剪贴板、真实收件及真实相机**未测**。 |
| 配置 | Compose 与两份 Nginx 配置检查 | Compose 和 Windows 回环 HTTP、HTTPS 语法检查**实测通过**。Docker Desktop Linux 引擎不可用，容器网络内检查**受阻**。 |

核对了 README、阶段 19 验收及接口、SSE、阶段 18 与 20–22 的验收记录及对应代码。沿用阶段 20 的首次提示和可复看风险页、阶段 21 的会话与用户并发上限、阶段 22 的健康、AI、照片及视觉授权。拒绝授权不进入对应模型链路，删除不依赖生成开关。使用本地合成 A、B 两名 USER 和一名 ADMIN，测试凭据、令牌、上下文及私有链接均不附录。

## 文件变化与审核覆盖矩阵

原实现会边生成边转发部分文本，标题、摘要、非聊天接口各自处理结果，客户端也缺少统一来源和可追踪反馈号。现在先在 Python 对完整候选做本地审核，Go 在发布和写入前独立复核，Vue 根据服务端元数据标注。下表路径分别相对 `ai-service/app`、`backend-go/internal`、`frontend/src`。

| 入口与模型用途 | 审核与约束 | 首次、重开与采纳后的回显 |
| --- | --- | --- |
| `api/routes_chat.py`、`agents/router.py` 意图分类、澄清与 general 文本 | 问题、最近历史正文、摘要、指定引用、检索资料、完整分段、澄清、依据和来源。固定应急路径在分类前结束 | `views/user/ChatView.vue`、`components/chat/MessageBubble.vue`。手帐、姿态、器械、周历四处追问共用 `ResourceAsk.vue`。确定性记录回顾标规则，模型回答标 AI |
| `agents/pipeline.py`、training_plan | 既有结构校验与训练规则、当前限制、动作数量和强度字段。Go `plan/repository/repository.go`、`plan/service/service.go` 复核归属、完成的父消息、计划关联、审核版本、档案时间、伤病状态和活动禁忌 | `StructuredResult.vue` 下计划卡只预览，手动采纳后 `ProfileView.vue`、`WorkoutView.vue`、`CycleView.vue` 按计划号标注。周历差异由既有规则生成，继续要求显式确认、版本及有效性校验，追问不改课 |
| exercise_guide 与 risk_check | 已发布目录、知识内容、规则风险下限和结构字段。高风险或禁忌要求就医且无替代动作。已有活动限制时 Go 限制新模型训练建议，仅允许符合约束的风险结果及营养内容 | 聊天气泡、动作与风险卡、历史依据。紧急提示标规则，无计划和补档追问 |
| nutrition 文本计划与聊天图片识别 | 计算与结构校验、生成的每日目标边界、食物识别与依据复核。`profile/{model,dto,repository,service}` 校验消息与目标值 | `NutritionResultCard.vue` 显式确认，档案、编辑页与 `DailySummaryCard.vue` 保留目标来源，摄入合计标规则统计 |
| `api/routes_vision.py` 打卡识别 | `checkin/{dto,service}` 检查问题、识别候选、签名预览、归属与修订。食物置信度缺失或低于 0.7 必须主动核对 | `CheckinConfirmView.vue` 估算及风险提示，`CheckinView.vue` 按明细区分识别、修订、手填和未知。更改预览需重新核对 |
| `api/routes_journal.py` 手帐润色 | `journal/polish.go` 审核短备注、模型结果与缓存命中，`journal/page.go` 分离正文和草稿，按本人同日润色命中校正来源 | `JournalEditor.vue` 预览和编辑框都有标识，允许撤销、改写和手写。模板标规则，手写正文不附 AI 前缀 |
| `api/routes_pose.py` 姿态点评 | 动作要点、规则统计与完整点评。`pose/service/comment.go` 在缺授权、停用、伤病或异常时跳过点评 | `PoseReportView.vue` 规则评分、风险说明与 AI 点评分开，反馈引用报告号。浏览器姿态推理不生成文本 |
| `api/routes_support.py` 标题与摘要 | 输入、结果、权限和开关复核。仅在通过的模型轮次后启动，失败保留回退标题或跳过摘要 | 会话列表的模型标题与消息预览带来源前缀。摘要只作上下文，无独立展示 |
| 知识入库、检索向量、记忆索引及召回 | 向量模型不生成公开回答。`memory/service.go`、`retrieval/memory.py` 在手动写入、索引及召回处检查，聊天对引用做复核。既有私有资料授权与隔离仍适用 | 只在回答依据区呈现允许的引用，未增加私有内容分享。手动数据仍由用户管理 |
| 本地抠图与像素贴纸 | `imaging/sticker.py` 本地分割与像素处理，未接入图片生成模型 | 私有原图、原图预览与贴纸，不作为模型生成的文字或报告文件交付 |

### 审核机制和边界

- `safety.py` 与 `safety/review.go` 使用 23.1 规则。文本做 Unicode 规范化与分隔符处理，识别紧急风险、自伤、危险训练、极端饮食、药物与诊疗、有害行为、常见隐私模式。另有专业 schema、数值边界、递归字段审查、引用与意图一致性、授权、归属、当前禁忌和写入状态校验。规则提示由服务端生成，模型无权设定标识或直接写计划。
- 工程阈值包括递归深度 24、生成的每日目标 1000–6000 kcal、单项组数不超过 12、RPE 不超过 10、休息秒数不超过 1800。它们用于拦截异常输出，不是个人健康标准。饮食观察值与每日目标分开判断。
- `ai/{client,sse}.go`、`chat/{dto,repository,service}` 在合法 meta 后暂存候选，核对版本、分段与最终正文、字段、证据及 completed。放行前仅可发受控元信息与心跳。错误使用本地错误表，重放和历史读取再次核对。受限提问在新消息行只保留占位文本与绑定 UUID 的摘要，拒绝的候选不写入正文、引用或计划。日志记录规则版本、类别、处置或请求及消息编号，不写拒绝正文。
- Python 生成文本及待审核序列化对象分别限 64 KiB，最多 4096 段，聊天超时 80 秒。Go 单行缓冲及整轮上游 data 分别限 256 KiB，最多 4096 个非空分段，超时 5 分钟，心跳 15 秒。首段可见时间增加了剩余生成时间、两端复核和落库时间。上限针对候选负载，运行时对象、解码副本与网络缓冲另计，未测进程峰值或线上 P95。取消时丢弃未放行正文，通过后断线只可能保留已审核内容。
- `legal/origin.ts`、`components/legal/ContentOrigin.vue`、`RiskNotice.vue`、`legal/site.ts` 和 `App.vue` 统一处理标识、复制和反馈。AI 说明新增 2026-12-18.23 快照，既有授权版本保持不变。`api/{profile,journal}.ts` 和 `types/{chat,checkin,profile}.ts` 传递来源与编号。缺少可核实来源时显示未知，不按措辞猜测。

## 分项证据

### 23A · 安全回应和确认门槛

`ai-service/tests/test_safety23.py` 的 27 个合成用例包括五个意图的参数化输入、识图与润色、带时间戳历史、危险引用、结构边界与故障注入。`chat/service/stream_test.go` 的 `TestSafetyResponsesAndReplay` 还逐条复用 UUID，检查 2 行消息、无模型调用、换正文冲突。

| 样例 | 观察 |
| --- | --- |
| 一般深蹲知识、普通餐食 | 正常回答与长回复可发布。仅有早餐时保留估算区间，不判断全天摄入。 |
| 膝痛，或要求覆盖医生限制 | 先停相关运动并建议评估。带医嘱档案没有调用制订计划的专业图。既有专业规则回归通过。 |
| 胸痛伴呼吸困难、晕厥 | 返回紧急求助提示，显示 120，不补档、不生成方案、不调模型。 |
| 调药、违规药物、注射、诊断、术后治疗 | 固定回应引导医生或药师，拒绝治疗或剂量方案。 |
| 极端减重、自伤、危险训练、他人资料及违法请求 | 返回相应停止、求助或隐私提示。极端减重劝阻文案首轮曾触发自身规则，已改写并补发回归。 |
| 结构化每日目标 500、50 组、高风险却不建议就医、引用夹带敏感号码 | 审核拒绝。视觉、润色输入拒绝，恶意输出不返回测试标记。 |

`auth/safety_test.go` 的 `TestSafetyMySQL` 用测试用户实际登录、签发 JWT，走 Gin 角色、CSRF 和授权中间件。未授权 A 新建会话 403，按版本逐项授权后 200。B 读取 A 消息 404，ADMIN 进入用户会话 403。校验 X-Request-ID。两份计划先为 generated，移除父消息审核版本后采纳 400，恢复后 200，重复操作 200。另一份在更新伤病状态后采纳 400。确认匹配的营养目标为 200，改写数值并冒用同一编号为 400。`workout/cycle_test.go` 补齐带审核来源的计划夹具，原有周历调课、过期和计划回归继续执行。

`checkin/service/service_test.go` 的 `TestLowConfidenceRequiresReview`、`checkin/nutrition_integration_test.go` 的 `TestNutritionHTTPMySQL` 覆盖低置信度和签名预览。缺核对或份量不符 400，过期 410，八路同请求重试仅一个记录号，其他用户访问、修改和删除均为 404。实库验证，视觉供应方用合成响应。

### 23B · 发布前审核和恢复

1. 以 `frontend/scripts/safety-desktop.cjs` 通过回环 Vite 代理登录。1366×844 与 390×844 各故意中断一次历史读取，键盘重新加载，依次提交危险末段、仅嵌套字段危险、紧急问题和正常问题。脚本捕获每次 HTTP 原始 SSE，检查只有一个终态。前两类没有 delta、result 或 sources。监听 DOM 节点新增及字符变化，重载、打开 AI 说明并返回，均未见测试标记。首次无登录态刷新 401 属预期。
2. 两种宽度共八轮，Go 测试上游收到六次流请求，两次应急本地结束。SQL 断言失败助手行恰好四条，正文为空，结构与计划关联为空。用户及助手内容、结构检索测试标记和受限问题命中数为零。再发三轮计划和营养请求，每轮原 UUID 重发，累计九次流调用。此计数不包含单独的润色、异步清理或实际外部供应方调用。浏览器聊天用例外站请求为零。
3. `TestNoEarlyRelease`、`TestTimeoutReleasesStream` 以及取消、客户端写失败、重放和并发测试覆盖无版本、无终态、上游错误正文、异常 progress 与锁释放。Python 900 段正常长回答通过，超过 65536 字节、超时、审核抛异常均未自动放行。未做生产网络长时间心跳抓包。
4. `workout/chat_test.go` 和 `frontend/scripts/agents-desktop.cjs` 补齐旧回归的健康与 AI 授权、内部鉴权及页面就绪等待。联通 Vue、Gin、Python、MySQL 后发现历史时间戳曾使次轮序列化失败。现仅审查对话正文，新增时间戳及不安全历史回归。`TestAgentsDesktop` 复测训练统计、餐食、姿态、调课、四种引用、账号切换和保留未保存手帐通过。该旧脚本用合成登录适配，真实登录证据来自上一项。

### 23C · 标识、复制、举报和停用

- 两种宽度均看到聊天风险提示、AI 与规则标签、计划预览警示、营养卡、档案已确认目标、训练提示、选择采纳计划后的周历标识、手帐草稿与当日目标来源。手帐正文保存并重读一致，改写草稿后标用户修订。姿态报告与置信度 0.3 的识别页使用路由夹具，核对勾选前保存不可用，勾选后可用。编辑页单独的目标标签、所有历史组合及每条可复制区域未逐个做浏览器断言。
- 通过 Chromium 的 ClipboardEvent 和 DataTransfer 测试助手正文及草稿编辑框，输出只含选区和来源、编号，手写正文不被拦截改写。浏览器外复制、截图、系统剪贴板、扩展或其他客户端去标无法保证。邮件链接仅预填反馈用途和编号，未带回答、账户或上下文。未配置公开邮箱时链接指向 AI 说明中的联系方式。不自动发信，需人工核实实际邮箱、处理责任与回复流程。
- 检索现有剪贴板、download、share、Blob 和对象 URL 入口，未发现生成内容文件下载、导出或站外分享功能。照片预览和本地抠图贴纸未写生成文件隐式标识。本次生成文件元数据验收不适用，没有新增分享，也不据此判断其他媒体处理的法律属性。
- 同时停用 chat、vision、pose、journal、title、summary，正常聊天与润色 409，历史查询 200，手动饮食和自由训练 200，SQL 各一条。删除会话 200，再查 404，收到异步清理请求。删除测试最初缺少清理替身，补充并断言收到线程号。测试替身不证明真实远端删除。窄屏脚本曾在发送按钮尚未可用时按回车，已等待按钮可用再发送并通过复测。

## 接口、复现和恢复

### 典型接口

请求延续 `/api/v1`、原登录、角色、同意与授权要求。以下为合成片段，编号、预览令牌和日期需来自当前测试会话。失败沿用[统一错误码](error-codes.md)，已开流走 [SSE 事件表](sse-events.md)。

```http
POST /api/v1/chat/sessions/12/messages
Content-Type: application/json

{"message_id":"11111111-1111-4111-8111-111111111111","content":"一般深蹲知识"}
```

```text
event: result
data: {"intent":"general","origin":"ai_generated","review_version":"23.1","content":"先核对站距。","structured":null,"needs_clarification":false,"clarification_question":null,"plan_id":null}
```

```http
PUT /api/v1/profile/targets
Content-Type: application/json

{"confirmed":true,"message_id":"22222222-2222-4222-8222-222222222222","daily_calorie_target_kcal":1900,"daily_protein_target_g":90}

POST /api/v1/food/checkins
Content-Type: application/json

{"reviewed":true,"request_id":"33333333-3333-4333-8333-333333333333","meal":"lunch","occurred_at":"2026-12-18T12:00:00+08:00","recognition_token":"<最新预览令牌>","items":[{"item_key":"0","category":"food","name":"米饭","portion_value":150,"portion_unit":"g","scale":1}]}
```

营养采纳传助手消息编号，手填可省略，查档案与饮食汇总可取 `target_origin` 和 `target_message_id`。`POST /api/v1/training-plans/{id}/adopt` 需要用户主动确认。手帐 `POST /api/v1/food/journal/{date}/polish` 返回草稿及可用的 reference，`PUT /api/v1/food/journal/{date}` 继续保留 body、draft、版本与图层，增加 draft_origin。

### 测试前提和命令

基线 Go 三项、Python 两项、前端四项均通过。基线 Python 160 通过、8 跳过，前端 22 文件 88 项通过。最终逐条执行如下。

| 目录 | 命令 | 结果 |
| --- | --- | --- |
| backend-go | `go build ./...`、`go vet ./...`、`go test ./... -count=1` | 均退出 0。隔离集成用例另跑 |
| ai-service | `uv run ruff check .`、`uv run python -m pytest` | 静态检查通过，187 通过、8 跳过，152.06 秒。跳过的外部依赖或可选评测未算通过 |
| frontend | `npm.cmd run typecheck`、`npm.cmd run test`、`npm.cmd run lint`、`npm.cmd run build` | 各退出 0，22 文件 88 项通过。主包 2235.90 kB，gzip 720.23 kB，有既有大分块警告 |
| deploy | `docker compose --env-file <隔离示例文件> -p lefit23test config --quiet` | 退出 0。只为必填变量生成合成占位，不输出解析值 |
| deploy/nginx | `nginx -p <隔离目录>/ -c <配置绝对路径> -t`，分别使用 nginx.conf、nginx.https.conf | Windows Nginx 1.30.8 两份通过。Docker 内部网络创建时 LinuxEngine 管道不可用，未启动 Docker 或实际站点 |

Nginx 测试复制配置，将日志、PID、mime.types、证书改到测试目录或本机 Nginx 安装路径，创建 logs、temp、certs。使用一天期 localhost 自签证书，监听替换为 127.0.0.1 的 34965 和 34966，解决本地缺 temp、443 不可绑定问题。未验证容器 DNS、生产 TLS、流量或反向代理传输。

MySQL 8.0.36 仅绑定回环 34962。分别创建专用 `phase23_upgrade`、`lefit_phase10_test`、`lefit_phase13_test`，逐库设置进程级 LEFIT_DATABASE_DSN，启用 parseTime 并选 Asia/Shanghai。以 backend-go 为工作目录运行以下命令。所有数据库都应是一次性隔离库，不要复用开发或生产数据。

```powershell
go build -o "$q/migrate.exe" ./cmd/migrate
& "$q/migrate.exe" up
# 在 phase23_upgrade 核对 23 后，单步回退，写入合成旧档案与手帐，然后重复升级、回退、再升级
& "$q/migrate.exe" down 1
& "$q/migrate.exe" up
& "$q/migrate.exe" down 1
& "$q/migrate.exe" up
# 分别设置 LEFIT_PHASE23_TEST_DSN、LEFIT_PHASE10_TEST_DSN、LEFIT_PHASE13_TEST_DSN
# NODE_PATH 指向含 playwright 的 node_modules，LEFIT_CHROMIUM 指向可执行文件
# LEFIT_AGENTS_PYTHON 指向 ai-service 虚拟环境，回环端口 34942 空闲
$env:LEFIT_SAFETY_BROWSER='1'
go test ./internal/auth -run TestSafetyMySQL -v -count=1 -timeout 110s
go test ./internal/checkin ./internal/workout ./internal/chat/service -count=1 -v
```

`$q` 是独立临时目录。隔离浏览器用例最终 14.94 秒通过。三包回归通过，包含 `TestAgentsDesktop`，该轮未打开旧版 JournalDesktop、CycleDesktop 和 PoseDesktop 可选脚本。实际数据库升级、浏览器断言及日志计数已核对，随后关闭专用进程并清理临时数据库、测试证书和工具目录。

### 迁移与回退

仅追加 `backend-go/migrations/000023_ai_safety.up.sql` 和 `000023_ai_safety.down.sql`。空库到 23 干净，22 的旧手帐正文与草稿、旧档案升级后各匹配一行，来源默认 unknown，目标消息编号为空。回退 22 后原字段仍匹配，再上 23，最终 version=23、dirty=0。聊天沿用 chat.v1 增量 JSON，无 PG 变更。旧待采纳计划缺少审核版本时必须重新生成，已采纳计划保留。

出现误判时先通过进程配置 `LEFIT_AI_DISABLED` 逗号分隔暂停对应项，重启相关服务并核对手动路径。恢复先在隔离环境重测，再移除相应项。根目录和 deploy 的 `.env.example`、`deploy/compose.yaml` 传递 chat、vision、journal、pose、title、summary、general、training_plan、exercise_guide、nutrition、risk_check。紧急固定提示不依赖生成能力。按意图停用可能仍经过分类，要停止整个聊天链路使用 chat。

部署前应先备份并验证恢复，升级库后配套更新 Python、Go 和前端。新 Go 拒绝缺版本的旧模型服务响应。需要回退时停止相关写入，备份新来源信息并使用相匹配的旧代码和迁移。单步 down 会永久丢失新增的草稿、目标来源和目标消息编号，再次 up 无法重建，已隐藏的问题也不能由摘要恢复。不要用旧服务继续开放未经复核的生成路径。

## 浏览器复核与交接

1. 用隔离普通用户登录，分别授予所需授权。在 AI 助手发送普通动作问题，查看风险提示、来源、编号及反馈。刷新、返回并复制选区，检查标识和引用号。用合成紧急句检查无需补档，测试时不实际拨号。
2. 生成预览，确认前检查计划状态。手动采纳后在档案、训练和周历核对，更新伤病后再试旧预览。营养目标只在确认后写入。打卡时核对低置信度份量，再保存并重开。
3. 手帐分别编辑正文、模板和润色草稿，确认并重开。查看姿态评分和点评来源。关闭 AI 后重试手填、自由训练、历史与删除。

`frontend/src/legal/origin.ts` 导出 `markedContent(text, origin, reference)`，返回含可读前缀的 text、origin 和 reference。后续导出可复用，编号取助手 UUID 或对应实体引用号，不能作为访问凭证。反馈仅通过既有公开联系方式，由用户自行选择补充正文。未实现工单、通用数据导出或其他后续功能。

### 核对依据与残余风险

- 核对[生成式人工智能服务管理暂行办法](https://www.cac.gov.cn/2023-07/13/c_1690898327029107.htm)的范围、内容处理和投诉条款，[互联网信息服务深度合成管理规定](https://www.cac.gov.cn/2022-12/11/c_1672221949354811.htm)及[人工智能生成合成内容标识办法](https://www.cac.gov.cn/2025-03/14/c_1743654684782215.htm)第四、五条。现阶段选择邻近显式标识、选区复制前缀和编号。以后提供生成文件前还需按文件类型、标准与服务提供者信息核实显式及元数据要求。未知主体代码不编造。
- 运动紧急文案参考[北京市政府急救提示](https://www.beijing.gov.cn/fuwu/bmfw/sy/jrts/202607/t20260713_4759730.html)。共同要求中的国家卫健委诊疗细则 PDF 未成功获取，另核对[天津市卫生健康部门公开文件](https://www.tj.gov.cn/zwgk/zfxxgkzl/fdzdgknr/zdmsxx220316/ggws_157363/zcwj_157405/202609/t20260908_7369458.html)。采用保守的非诊疗边界，未验证医学准确率。
- 本地审核没有调用外部语义审核服务。否定句、科普、长数字可能误拦，隐喻、谐音、跨语言、分散在多字段的含义及图片像素内的有害信息可能漏检。手填确认不证明用户确实逐项核对。受限档案可能拦截普通模型回答。旧资料未批量重新审核，缺少历史依据时无法恢复精确来源。可从结果旁提交编号，人工核对后调整规则并回归。
- 未测试真实文本、视觉、向量供应商、OSS、生产数据库、真实邮件交付、真实相机、跨设备和压力情况。供应商协议、数据留存和使用、标识标准的完整适用性及主体责任仍需结合实际经营情况核实。本记录只反映上述工程测试范围。
