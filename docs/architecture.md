# 架构与数据流

> 记录日期：2026-12-05。本文描述**已实现**的链路；未执行或未验证的内容在 `docs/phase-09-acceptance.md` 中单列。规范性来源见项目提示词 `00`–`09` 与 `07A`。

## 1. 运行拓扑

```mermaid
flowchart LR
    B["浏览器<br/>Vue 3 + MediaPipe(本地)"] -->|"HTTPS / HTTP"| N["Nginx<br/>唯一公开入口"]
    N -->|"/api"| G["Go API<br/>:8080 公开 / :8081 内部"]
    G --> M[("MySQL 8<br/>业务数据")]
    G --> R1[("Redis DB 1<br/>缓存/限流")]
    G --> PG[("PostgreSQL 16 + pgvector<br/>分块与向量")]
    G -->|"内部共享密钥<br/>仅容器网络"| P["Python AI 服务<br/>FastAPI + LangGraph"]
    P --> R0[("Redis DB 0<br/>LangGraph checkpoint")]
    P --> R2[("Redis DB 2<br/>检索缓存")]
    P --> PG
    B -->|"STS 临时凭证直传/签名 URL 读取"| O[("阿里云 OSS<br/>私有 bucket")]
    G -->|"签发凭证/校验/签名"| O
    P -->|"文本/视觉/Embedding"| X["模型供应商<br/>DeepSeek 兼容 / 百炼"]
    N -->|"/ 静态资源"| B
```

- 只有 Nginx 发布宿主端口；MySQL、Redis、PostgreSQL、Python 和 Go 内部接口只在 Compose 的 `lefit` 内部网络。
- Python 不连接业务 MySQL；它通过 Go 内部接口读取档案摘要、文件元数据和索引任务。
- 文件二进制只在 OSS；MySQL 只保存 object key 与元数据。数据库和日志不保存完整 URL 或签名 URL。

## 2. 两条视觉链路

### 2.1 姿态识别（浏览器本地推理）

```mermaid
sequenceDiagram
    participant C as 浏览器摄像头
    participant ML as MediaPipe PoseLandmarker<br/>本地 WASM + task 模型
    participant F as frontend/src/pose<br/>角度/状态机/规则纯函数
    participant UI as Canvas / 语音
    participant G as Go API
    participant DB as MySQL

    C->>ML: getUserMedia 1280×720@30fps（帧不上传）
    ML->>F: 33 个关键点（世界坐标 + 归一化坐标）
    F->>UI: 骨架、阶段、计数、规则提示
    F->>UI: speechSynthesis 中文提示（可静音）
    loop 每 5 秒或每组结束
        F->>G: POST /api/v1/pose/sessions/{id}/events<br/>seq、rep_index、min_angle、issue_codes
        G->>DB: 按 (session_id, seq) 幂等写入<br/>pose_event_batches / pose_rep_events
    end
    F->>G: POST /api/v1/pose/sessions/{id}/finish
    G->>DB: 聚合、质量分、pose_reports
    G->>G: 可选调用 Python /internal/v1/pose/comment
```

- 视频帧、关键点视频流不落盘、不上传；服务端只收到关键点摘要、判定事件和计数。
- 规则执行唯一位置是前端纯函数；Go 只做状态校验、幂等、聚合与报告。
- 会话与报告保存 `rule_version`，历史报告按当时规则解释。

### 2.2 食物/物品识别与饮食打卡

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant G as Go API
    participant O as OSS
    participant P as Python AI
    participant V as 视觉模型
    participant DB as MySQL

    B->>G: POST /api/v1/files/presign（图片 ≤ 8MB）
    G->>B: file_id + STS 临时凭证
    B->>O: 直传原图（服务端不中转字节）
    B->>G: POST /api/v1/files/{id}/confirm
    G->>O: 图片信息接口校验真实宽高/格式/像素
    G->>DB: files 元数据（object_key、尺寸、状态）
    B->>G: POST /api/v1/food/recognitions（file_id）
    G->>P: 内部接口传原图 ID 和补充说明
    P->>G: 内部鉴权读取原图字节
    P->>V: 仅原图进入视觉模型
    V->>P: 物品项、类别、份量、热量区间、置信度
    P->>G: 结构化识别结果或追问
    G->>B: 返回结果和 Go 签发的短期令牌
    opt 仅调整份量
        B->>G: 提交初始令牌、修正值和递增版本
        G->>B: 返回重算区间和新预览令牌
    end
    B->>G: POST /api/v1/food/checkins（用户确认）
    G->>DB: food_checkins / food_checkin_items
```

- `food` 与 `non_food` 都可用于贴纸展示；`non_food` 不参与热量、宏量营养素或目标完成度汇总。
- 识别仅使用原图 `file_id`，追问可追加 `question`。相机和本地文件均经用户预览确认后才申请 STS。
- 阶段 10 在 MySQL 为每张原图维护一个预览版本。确认时在写入打卡的同一事务内消费版本。手动新增走独立接口，原图和贴纸均为空。更正时锁定本人记录及明细，删除由外键级联。日汇总、日历、AI 摘要按需读取，数据提交后失效档案缓存。

## 3. 打卡贴纸派生链路

```mermaid
flowchart LR
    A["原图 files.variant=original"] -->|"Go worker 领取<br/>files.status=pending"| W["贴纸派生任务"]
    W -->|"内部接口取原图字节"| P["Python 抠图<br/>本地 ONNX u2netp"]
    P -->|"pixel: 量化+最近邻放大<br/>cutout: 仅抠图"| PNG["透明底 PNG<br/>白描边 ≤512px ≤200KB"]
    PNG -->|"Go 写回派生 file 记录"| D["files.variant=sticker<br/>sticker_style / style_version"]
    D --> O[("OSS")]
    W -->|"失败/超时"| F["status=failed<br/>error_key=FOOD_STICKER_RENDER_FAILED"]
    F --> UI["前端回退显示原图<br/>不阻断识别与打卡"]
```

- 幂等唯一键：`(parent_file_id, variant, sticker_style, style_version)`；同一原图同一风格只生成一份。
- 默认风格 `pixel`，用户可切换 `cutout`；两种风格各自生成、各占每日配额，旧风格不删除。
- 原图是唯一事实来源；派生图跟随原图生命周期，二者权限、日志与审计规则一致。

## 4. 文件上传与签名 URL 读取

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant G as Go API
    participant STS as 阿里云 STS
    participant O as OSS

    B->>G: POST /api/v1/files/presign<br/>kind、mime、size
    G->>G: 校验用户、类型、大小、小时限流
    G->>STS: AssumeRole（RAM 子账号）
    STS->>G: 临时 AccessKey/Token（短时）
    G->>B: file_id + object_key（服务端生成）+ 临时凭证
    B->>O: 直传对象
    B->>G: POST /api/v1/files/{id}/confirm
    G->>O: 真实解码/图片信息/文档解析校验
    alt 校验通过
        G->>G: status=ready、写入宽度/高度/哈希
    else 校验失败
        G->>O: 删除对象
        G->>G: status=failed
    end

    B->>G: GET /api/v1/files/{id}/url
    G->>G: 按当前 user_id 校验归属
    G->>O: 即时签名（≤15 分钟）
    O->>B: 短时 URL（不落库、不写日志）
```

## 5. 聊天链路（request_id 贯通）

```mermaid
sequenceDiagram
    participant B as 浏览器
    participant N as Nginx
    participant G as Go chat
    participant P as Python LangGraph
    participant DB as MySQL

    B->>N: POST /api/v1/chat/sessions/{id}/messages<br/>message_id(UUID) + content/image_file_id
    N->>G: /api（SSE 关闭缓冲）
    G->>G: RequestID 中间件生成 request_id
    G->>DB: 校验会话归属、message_id 幂等、生成并发
    G->>P: 内部流式请求 + X-Request-ID
    P->>P: 风险与明确事实分流，其余由 LangGraph 分类
    P->>G: 按本人身份读取聚合事实、已发布资料或记忆授权
    P->>P: 按需检索并核验，保留一个主意图
    P->>P: general / training_plan / nutrition /<br/>exercise_guide / risk_check
    P-->>G: meta（selected_agent、request_id）
    P-->>G: sources（可选公共检索引用）
    P-->>G: delta（增量文本）
    P-->>G: result（结构化结果，如训练计划）
    G->>DB: 边转发边落库（消息、意图、引用、结构化结果）
    G-->>B: SSE meta/sources/delta/result
    P-->>G: done（tokens、耗时）
    G->>DB: 标记 completed/cancelled/failed
    G-->>B: done
    Note over G,P: 客户端停止/断开 → ctx.Done → 关闭上游 →<br/>保留已输出文本并标记 cancelled
```

- 同一 `message_id` 重放返回已保存结果；失败消息不进入后续上下文。
- 每 15 秒 `: ping` 心跳由 Go 发出；Nginx 只做无缓冲转发。
- 上下文取最近 10 轮，更早内容摘要 ≤300 字；`thread_id` 由服务端生成并绑定用户与会话。

## 6. 姿态课会话生命周期

1. `POST /api/v1/pose/sessions`：`action_type`、`view_angle`；平板支撑可提交 `planned_duration_ms`（10–600 秒，默认 60 秒）。从训练动作进入时同时提交 `workout_id`、`move_id`。返回 `session.id` 与当次规则配置。
2. 训练中每 5 秒或每组结束：`POST /api/v1/pose/sessions/{id}/events`，递增 `seq`；Go 按 `(session_id, seq)` 与 `(session_id, set_index, rep_index)` 幂等写入。离线最多在内存缓存 200 批，恢复后按原序号重放。页面隐藏、暂停、卸载和 pagehide 释放摄像头、推理器和语音。
3. `POST /api/v1/pose/sessions/{id}/finish`：Go 聚合，生成质量分与报告；统计先提交。完整报告的可选点评有 10 秒预算，向 Python 提供档案摘要、本次统计、检索要点。
4. 未送达事件、序列缺口或聚合不完整：`data_status=degraded`，不产出完整质量分；结束后的会话拒绝新事件。超时（60 分钟）由 Go worker 自动结束。

## 7. 时区与一致性

- 饮食切日、连续打卡、日汇总固定使用服务端 `Asia/Shanghai`，不使用浏览器本地时区。
- 文件、消息、索引任务、姿态事件均有唯一键或幂等键；重复请求不追加重复记录。
- 上传对象在确认阶段做真实解码校验；未确认对象按 `pending_expire_after` 清理。

### 7.1 私有日页

- Vue 在 `/checkin/:date?` 并行读取旧饮食日汇总、打卡、月历和 [手帐接口](phase-11-acceptance.md#api)。近七天跨月时补读上一个月。无日页时使用旧贴纸分组和餐内坐标生成布局，首次保存才落库。
- 记生活沿用 food_image 私图、文件确认和本地派生 worker。按原图与风格取得同一任务，页面取消旧轮询并忽略迟到结果。日页没有营养写路径。只读训练摘要插槽按所选日期独立查询，加载失败可单独重试。
- Go 从认证上下文取用户。保存时锁定并检查本人原图和同日源记录，再按版本更新整页和图层。源打卡移日时同事务清除关联图层，删除时由外键级联。月历封面重新过滤文件状态。
- 默认文案在浏览器生成。主动润色才经鉴权内部请求发送饮食记录数、已保存的生活照数量和另填的可选短句。Go 先占用唯一内容摘要，Python 禁用模型重试并校验 JSON。返回值只用于前端草稿，输入变化会丢弃旧响应。

### 7.2 器械与标准动作

- Vue 的 `/equipment` 把检索条件及页码放在路由查询中。用户与 Python 内部工具共享 Go 的已发布查询，关联动作通过 EXISTS 筛选，避免多对多关系放大总数。内部工具未找到器械时，还可查询徒手动作。详见[目录接口](phase-12-acceptance.md#api)。
- Go 在 `internal/equipment/model/catalog.go` 定义标准肌群。管理员维护动作和器械，关联与器械写入在同一事务内完成。照片使用原有器械图上传和临时签名。步骤图加入已发布图片授权及文件引用保护。
- 目录缓存 v2 键包含 MySQL 版本和原 Redis 计数，列表额外包含筛选摘要及分页。写事务改变版本，旧缓存按 TTL 过期。动作目录及候选直接读 MySQL。只按已发布、动作模式、共同主肌群、器械或徒手选项和用户排除条件返回替代依据。
- Python 计划代理不采用模型猜测的动作 ID。Go 在生成计划、读取和采纳时根据当前目录匹配名称。旧计划持久化内容不回填。姿态检测仍使用阶段 07 的三种动作码。

### 7.3 今日训练

- Vue 的 `/workout/:id?` 通过鉴权公开接口访问 Go。默认展示最近采纳的计划，聊天卡片可指定已采纳计划。Go 校验归属、状态、周期周和模板日，复用已发布目录及替代筛选，复制动作目标。每次编辑只操作本人实例。
- 开始时按用户串行创建，数据库唯一键限制同时进行或暂停的训练。编辑时锁定实例并校验版本。保存动作、组、计时和结果使用同一事务。结束和更正同事务写入不可变快照。统计仅取当前已完成实例，按上海开始日归档。
- 首页、档案和手帐读取同一组摘要。日页不保存训练副本，训练不会修改日页正文。档案缓存于结束或更正提交后失效，AI 上下文另从 MySQL 读取近 28 个自然日的实际统计，避免使用过期训练值。Python 继续走鉴权的 `training-summary` 与 `ai-context`，只接收汇总。个人反馈不进入提示词。
- [阶段 13 的接口及统计口径](phase-13-acceptance.md#api) 继续只计算结束的训练。阶段 14 在用户核对后用 [import_pose](phase-14-acceptance.md#api) 写入组来源，复用版本锁、实际值校验和汇总。相同来源组最多写入一次。独立姿态报告不创建训练。

### 7.4 每日状态与历史回顾

- 首页调用本人 `/api/v1/daily-state/:date`。问卷写入按用户锁和日期版本校验，器械沿用档案的分类 ID。饮食声明绑定所见食物记录版本。问卷独立于档案、计划、训练和日页。
- Go 在同一可重复读事务中读取所选上海日期及前 13 天，计算当日、近 7 天、前 7 天。食物用 checkin_date，训练用 training_date，姿态用 started_at。只读确认过的食物、结束训练的当前结果、姿态报告与问题事件、手动问卷和必要的档案与采纳信息。不会把旧的 28 天统计或最近 5 场报告当作周汇总。
- 无每日派生表或 Redis 摘要副本。写入、移日、更正和删除后，下一次读取直接使用新事实，响应禁止浏览器缓存。沿用饮食和训练提交后的档案缓存失效，增加问卷保存、姿态结束和过期后的本人失效。手帐文字和布局不触发状态计算。
- 确定性规则和操作范围集中在 `backend-go/internal/daily/rules.go`。Python 仅经鉴权内部端口按需读取精简摘要，阶段 18 已在聊天和计划生成前复用该聚合。见[接口、判定优先级及限制](phase-15-acceptance.md#api)。

### 7.5 训练周期与调课

- 用户在 `/cycles` 显式选择一份已采纳的模板。Go 通过原 workout 路由组挂载本人周期接口。以起始日划分七日窗口，按上海日期落表。未启用周期时沿用旧训练入口，活动周期从周历启动。
- Go 在同一事务中调用 `daily.Snapshot`，结合动作目录版本、问卷、姿态可比证据和排程版本生成临时提案。读取不写库。接受或拒绝时锁本人行，在可串行化事务中重算，校验摘要和未开始状态。接受写排程与事件，拒绝只写事件。撤销写递增版本。开始时复用阶段 13 组构造与计数，绑定排程版本并冻结目标。
- 在 ai-service 执行 `uv run python -m app.rules.cycle` 可由 Python 现行禁忌规则导出 Go 内嵌词表。修改规则后同步导出、核对版本、跑一致性测试并重建 Go。健康限制优先沿用阶段 15 暂停判断。周期决策不发模型请求，不把训练反馈交给模型，不解释自由文本进阶规则。见[调课规则与例子](phase-16-acceptance.md)。

### 7.6 个人长期记忆

- Vue 的 `/memories` 只访问 Go 登录接口。授权按用户保存，默认关闭，明确保存的日期或七日窗口才订阅事实变化。阶段 15 的事实聚合提供白名单统计，周期来源来自已结束训练保存的阶段 16 版本。偏好和反馈使用本人输入的短句。来源更正与旧摘要失效在同一 MySQL 事务完成。
- Go 后台按行领取最新修订，提交租约后才发内部 HTTP。Python 回查当前任务，单独调用无缓存向量客户端，写入独立 PG 表。清理只保留版本标记。Go 领取和完成均校验状态，过期工作不能覆盖新版本。失败可恢复，训练写入不等待向量服务。
- 个人回顾在 Python 聊天入口按明确语义分流，绕开公共检索、模型路由和 checkpoint。精确组数走 Go 每日统计。语义检索先取本人有效版本列表，在 PG 过滤并排名，再从 Go 回查命中片段。历史引用直接显示日期、来源、版本，不能替代当前禁忌核查。聊天原记录独立保留，生成后续上下文与聊天摘要时过滤带个人记忆标记的助手回答。
- 详见[授权、任务、索引与降级](phase-17-acceptance.md)。外部向量供应商只接收摘要或查询主题，不传身份和原始文件。原有聊天服务的用户提问、标题和历史管理仍遵守原链路。

### 7.7 单轮协作与依据

- 每次请求创建一个 Turn 和一个 ToolExecutor。明确的风险优先。统计、姿态回顾、记忆回顾和调课预览使用确定性回答。其他问题由意图图分类，专业图依次校验必要信息、读取公共知识和目录、运行一个主 Agent、应用规则并核对输出。当前事实和工具对象不写入意图 checkpoint。Go 保留最多 10 轮历史，Python 取最近 12 条、每条最多 1200 字用于回答，分类只读其中最后 4 条。
- 核对上周组数使用 daily-state。组合请求通过内部 chat-facts 一次获取所需域，在可重复读事务中复用 daily.Snapshot、daily.MemoryWindow、Calendar.adviseSnapshot 和本人最新有效姿态报告。调课只能看到简化差异。提案键只在原周历页面按当前数据生成。
- 偏好沿用私有检索的授权清单、版本和正文复核。复合请求只向生成流程提供识别出的活动名称。公共检索仅用固定词表抽取的主题，沿用向量、中文全文、RRF 和版本缓存。命中缓存时也核对发布版本。缺失证据显示在个人依据区，历史记忆不会充当知识库分块。
- 参见[阶段 18 的工具上限和场景](phase-18-acceptance.md)与[SSE 字段](sse-events.md)。每日问卷、训练计划、打卡、记忆和聊天的归属保持独立。

## 8. 已知边界

- 姿态规则局限见 `docs/pose-limitations.md`。
- 贴纸分割使用轻量 `u2netp` 量级权重，对细长物、透明物边缘质量有限，不能宣称达到商用抠图精度；失败只降级展示。
- 生产摄像头需要 HTTPS 安全上下文；本机 `http://localhost` 被浏览器视为安全上下文，可用于本地验证。

## 9. 桌面今日工作区与带引用追问（阶段 19）

UserLayout 按当前账号和详情 ID 重建页面。HomeView 复用 DailyCard 的单次每日状态请求。当天再并行取训练概览、本人档案、周历和手帐，历史日只追加手帐。每次读取递增序号，晚到结果不得覆盖新日期。窗口重新聚焦或保存状态时更新，填写问卷期间保留输入。各请求有独立读时点，实际写入仍以 Go 重新校验为准。首页没有模型调用、照片上传或摄像头请求。

ResourceAsk 保持原页挂载，首次发送才创建聊天会话。useChatStream 负责一次刷新和取消。Go 在 PrepareStream 校验会话、引用及幂等键，workout.Service.ResourceFacts 按本人或公开状态投影必要事实。日页取当日汇总，报告精确匹配，周历复算，器械查当前发布行。内部请求复用鉴权聊天通道。Python 对固定核对问题直接回答，其他追问只把投影作为数据传给通用回答路径，风险表达优先走原风险检查。引用不会作为公共向量查询。新引用会话用固定类型与日期作标题。详见[阶段 19 API](phase-19-api.md)。
