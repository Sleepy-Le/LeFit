# LeFit 阶段 25 验收记录

2026-12-19，Windows 本机回环隔离。按[共同要求](ai-prompts/compliance.md)和[阶段 25 任务书](ai-prompts/25-release-review.md)执行。**工程回归在下列范围内通过，暂缓正式开放评审。** 本地证据不能替代真实供应商、证书、容器网络、备份与持续留存验证。公众自行注册保留。没有操作真实账号、生产库、云资源或真实环境文件，没有发布、备案、通知或执行 UI 任务书。

## 1. 改前、改后与判定

对照 [README](../README.md)、[09 部署](phase-09-acceptance.md)、[19 验收](phase-19-acceptance.md)、[接口](phase-19-api.md)、[追溯](phase-19-traceability.md)以及下表各批任务和验收记录。当前为独立登录注册页，协议就地阅读，用户及管理端均有权利面板。无独立 UI 改版入口。无 Git 元数据，按文件及行为记录，不覆盖旧验收与截图。

| 文件，路径相对项目根目录 | 初查风险或旧行为 | 本次处置与复测 |
|---|---|---|
| backend-go/cmd/adminseed/main.go、main_test.go，deploy/.env.example、compose.yaml | **阻断**。重复初始化会为同名既有账号追加 ADMIN。示例管理员用户名有默认值 | 拒绝提升同名 USER、混合及空角色，单一 ADMIN 幂等。去掉 Compose 默认用户名，拒绝示例密码及超出 16–72 字节的初始化密码。TestSeedNeverPromotesUser 核对拒绝后角色仍只有 USER，新 ADMIN 重跑仍一项。既有环境须另审历史角色与会话 |
| backend-go/internal/platform/config/config.go、config_test.go，deploy/compose.public.yaml | 生产 Secure 已强制，但可能复用密钥、使用 HTTP 来源。基础 Compose 共用迁移与运行权限，PG 初始化用户可绕过 RLS | 正式环境拒绝相同或占位 JWT/内部密钥，要求单一 HTTPS 来源。TestProductionIsolation 覆盖拒绝和通过。新增生产叠加文件分开 Go MySQL、PG 探针、AI PG 三个运行身份。只引用已开通账号，不自动提权 |
| deploy/nginx/nginx.conf、nginx.https.conf，compose.yaml，test_gateway.py | 两份原格式都已无完整 $request 和 Referer，仍缺时间和耗时。原生异常可能附请求内容，HTTPS 跳转使用传入 Host，探针跟随重定向 | 固定域名校验、独立回环健康检查、内部路径拒绝、JSON 白名单、抑制含原请求的运行错误、细分超时、禁止上游响应落临时文件，聊天禁压缩及缓冲。两套分别通过 nginx -t 与实际请求，详见 25G |
| backend-go/cmd/api/main.go、cmd/migrate/main.go，internal/platform/logging/logger*.go、database/gorm_logger*.go，internal/middleware/{logger,recovery,error,audit,error_redact_test}.go，internal/rights/routes.go、safety/review.go、chat/service/stream.go | **阻断**。panic 值、SQL/驱动错误、实际路径、部分上游错误和内部编号可能进入共享日志 | 全局结构化字段白名单，去掉 SQL、异常正文、堆栈及实际审计路径，保留模板与状态，按用途标记操作和审核。TestContainerFields、TestReleaseEventsOmitPrivateFields、TestErrorHandlerDoesNotLogSensitiveCause、TestSlowSQLLoggerOmitsSQL 验证。错误排查改凭请求号、状态和计数 |
| ai-service/app/main.py、api/{routes_chat,routes_imaging}.py、clients/embeddings.py、retrieval/search.py，tests/test_release_logging.py，deploy/docker/ai-service.Dockerfile | Uvicorn 访问日志、贴纸及缓存异常可能附 URL 或正文 | 关闭原始访问日志、过滤依赖异常、校验请求 ID，去掉异常栈和聊天意图。test_dependency_exception_and_access_are_private 通过。第三方平台、系统和宿主代理日志仍待独立核查 |
| deploy/preflight.py、log-archive.mjs、log-archive.test.mjs，[运行手册](public-site-runbook.md)、[错误码](error-codes.md)、README | 缺正式配置检查和跨月验证 | 默认只查示例，密钥不回显。归档按用途分段，仅保留白名单字段，以 AES-GCM 校验完整性，支持计数检索和显式到期清理。宿主采集作业、独立签名清单、异地不可变副本、告警接收仍需落地 |
| frontend/src/legal/site.ts、backend-go/internal/terms/terms.go | 原隐私政策只笼统说明日志 | 保留 .24 快照，新增 2026-12-19.25，摘要说明日志用途、范围和期限。只重确认变更项。分项授权沿用 2026-12-18.22，不替人授权 |
| backend-go/internal/auth/{public,abuse,privacy}_test.go、checkin/nutrition_integration_test.go、daily/integration_test.go、memory/{bridge,service}_test.go、workout/workout_test.go，frontend/scripts/consent.cjs、{terms,abuse,daily,cycle,journal,memory,safety}-desktop.cjs | 多个旧测试缺分项授权，旧记忆桥缺修订和回调，举报链接变成两个，未知置信度需核对 | 测试账号走分项决策、真实授权表和复查。旧记忆开启及清空接口拒绝，改用授权页与验密入口。更新截图输出目录、选择器、可解码测试图及核对动作。另补拒绝两项授权后手动保存和重试的 SQL 断言 |

## 2. 20A–24C 逐项复核

实测通过指列明断言在本地执行。仅模拟通过表示依赖替身，未测与受阻项不能按成功计。下列 Go 包相对 backend-go/internal，浏览器脚本在 frontend/scripts。

| 编号与依据 | 实现及测试 | 操作、预期与实测证据 |
|---|---|---|
| 20A [任务](ai-prompts/20-public-terms.md) / [记录](phase-20-acceptance.md) | auth/public.go、terms，TestTermsMySQL、terms-desktop | **实测通过**。匿名直达五份文件及历史，刷新、返回、Esc、键盘重选。注册失败回滚 0，成功 A 一角色三确认，重复 409，不需要邀请或手机，刷新不恢复密码 |
| 20B | auth/public.go、legal/site.ts，TestPublicAllowlist | **实测通过**。配置首次失败后重试，验证字段白名单、ICP 居中和官方跳转。公安配置缺失、残缺及不安全地址隐藏，完整合成配置显示。真实字段未测 |
| 20C | ReviewTerms、ConfirmationFields、RiskNotice，TestTermsMySQL | **实测通过**。旧 B 从 0 到 3，模拟隐私版本变化再至 4。旧版本 409，拒绝退出仍保留数据。三个视口共 30 次提示检查，详见下表 |
| 21A [任务](ai-prompts/21-abuse-prevention.md) / [记录](phase-21-acceptance.md) | auth/handler、platform/ratelimit，TestAbuseMySQL | **实测通过**。占满两个哈希租约返回 429，释放后共享出口注册、冲突、超额，等待从 60 降至 1 秒，窗后 200。IPv6 和代理对照。4 用户、12 确认，未单独计量 bcrypt 调用总数 |
| 21B | middleware、cmd/api/resources.go、file/service，TestConcurrentBudgets、TestResourceBudgets、TestFileGlobalDailyRedis、TestRateLimitFailsClosedWhenRedisFails | **实测通过**。真实 Redis 计数与释放，断开客户端后注册 503。USER 管理接口 403，ADMIN 200。刷新缺来源和异源 403，轮换重放两枚均 401，有效刷新令牌 0。超时、取消按测试故障注入 |
| 21C | 两套网关、abuse-desktop、test_gateway.py | **实测通过**。1366 与 390 下注册 400→429→200，登录 401→429→200，倒计时后人工恢复。聊天和追问各一次 429、仅创建一会话为**仅模拟通过**。网关未对真实服务触发流量峰值 |
| 22A [任务](ai-prompts/22-privacy-consent.md) / [记录](phase-22-acceptance.md) | privacy、auth/privacy_test.go，TestPrivacyMySQL、privacy-desktop | **实测通过**。健康、AI 都拒绝时聊天 403，手动饮食相同请求两次 200、无原图仅一行。单独开启后撤回，过期修订 409，B 无 A 的历史，ADMIN 403，迟到更新 0 行，待清理记忆 1 行 |
| 22B | app/privacy.py、tests/test_privacy.py，test_provider_fence、TestPrivacyRevokesInFlightIndex、TestMemoryBridge | **仅模拟通过**。本地 HTTP 收到聊天、追问、标题、摘要、润色、向量共 6 次，禁发标记 0。撤回及重试后仍为 6，润色仅 note、food_records、photos。真实 Go、FastAPI、原生 PG 桥接验证纠正、关闭、重开及 A/B 隔离，向量为替身 |
| 22C | PhotoPicker、cleanImage、file/service、usePoseCamera，TestPrivateImageMySQL、TestPoseDesktop | **实测通过**。浏览器及 Go 侧 JPEG 36×12 转 12×36，位置标记移除。仅生活照授权时视觉请求 0，拒绝相机可手填，取消后轨道 ended。相机和 OSS **仅模拟通过** |
| 23A [任务](ai-prompts/23-ai-safety.md) / [记录](phase-23-acceptance.md) | app/safety.py、internal/safety，test_precedence、test_all_agents、test_doctor_and_reference、test_non_chat | **实测通过**。五类 Agent、常识、疼痛、紧急信号、用药、极端减重与结构限制按合成样例断言。模型候选、识别与润色为替身，规则仍可能误判漏判 |
| 23B | chat/service/stream.go、TestSafetyMySQL、safety-desktop | **实测通过**。合成末段与结构风险在 SSE、DOM、历史及 SQL 中核对，失败助手记录 4 条正文空且无卡片与计划，禁发标记命中 0。重新加载、重复 UUID、超时和取消回归。模型和异常注入**仅模拟通过** |
| 23C | ContentOrigin、TrainingPlanCard、CheckinConfirmView、JournalEditor、RightsPanel | **实测通过**。两种宽度复看来源，复制事件保留编号，手写原文不改，邮件主题不带正文并有站内工单。无置信度先禁用确认，主动核对后可保存。JSON 含来源。系统剪贴板、外发邮件、导出文件标识适用性未验证 |
| 24A [任务](ai-prompts/24-data-rights.md) / [记录](phase-24-acceptance.md) | rights/{routes,export}.go、TestProjection、TestRightsLab、rights-desktop | **实测通过**。A 导出 34 区非空，无 B 邮箱、工单、凭据或对象键。B 用 A 许可、过期下载和跨人删除均 409。申诉重复 409，B 管理 403，ADMIN 受理答复两条审计。撤回后训练仍 1，B 指标仍 1 |
| 24B | rights/cleanup.go、TestRightsLab、TestVersionsAndPrefix | **实测通过**。错密 5 次 401 后 429。并发注销一成功一拒绝，唯一任务，旧访问 401、刷新失效，旧标签页跳出。**仅模拟通过**。对象失败、重建 worker、凭证剩余窗口和迟到件，复扫后 review 再人工登记。未真实等待 65 分钟 |
| 24C | TestRightsLab、tests/test_rights.py 中 test_delayed_projection_and_redis | **实测通过**。分库计数与离线备份重放见 25F。OSS、真实处理商、历史无归属缓存及整站灾备按下表限制判定 |

## 3. 七条旅程及验收证据

| 旅程 | 浏览器或运维复验路径 | 本轮结果及处理 |
|---|---|---|
| 25A | 匿名访问根入口，在登录页底部进入法律与帮助。打开协议、隐私、敏感信息、AI、运动风险及历史。注册表先不勾，再逐项确认，登录刷新。旧账号先拒绝退出，再登录补确认 | 20A–C **实测通过**。真实本地 JWT、MySQL 和刷新 Cookie。真实域名、备案号及公网登录未测 |
| 25B | 同出口重复注册、等待倒计时后手动重试，切换来源，检查登录、文件签发、消息和追问 | 21A–C **实测通过**。Redis 关闭客户端、占满与释放租约、文件日限额和重试分别测试。浏览器聊天超额与故障为替身。误伤先查真实地址与预算，见[运行手册](public-site-runbook.md) |
| 25C | 隐私与安全中拒绝健康和 AI，前往器械库、手动录入，再单独开启、另一标签撤回、返回重试 | 22A–B 本地权限和持久化**实测通过**。浏览器验证手填入口，接口实际保存，器械另用目录实例。捕获的模型外发**仅模拟通过** |
| 25D | 手帐选生活照、餐照，补描述，改份量并核对，保存、月历回看，检查润色草稿。姿态页先拒绝、再开、暂停、导入、返回 | TestJournalDesktop、TestNutritionHTTPMySQL、TestSafetyMySQL、TestPoseDesktop **实测通过**。餐照两次识别，生活照无额外识别，日页保存后回看。姿态 6 批 JSON 未见原视频，离页与隐藏释放。图片传输、视觉、润色、虚拟相机和语音**仅模拟通过** |
| 25E | 普通问答看依据、风险问题看处置，预览后采纳，周历核对差异、接受或撤销。刷新历史，复制，打开反馈和工单 | TestSafetyMySQL、TestAgentsDesktop、TestCycleDesktop **实测通过**。合成上游调用断言 9 次。预览 generated，移除审核版 400，恢复后两次采纳 200，档案变化后 400。调课由本人确认，复制保留标识。真实模型未测 |
| 25F | A 验密下载、撤销、申诉。B 尝试越权，管理员受理答复。A 注销，旧标签页刷新，故障后管理员重试，离线恢复 | TestRightsLab 两种宽度**实测通过**，外部请求 0。备份轮并发返回 200 和 403，旧凭证拒绝，复核不会显示全部副本已销毁。下表列出各存储边界 |
| 25G | 合成配置检查，两套入口、归档、容量不足、损坏恢复、权限与断点重放。复查五项功能 | 本机**实测通过**。见下文。Linux 容器网络、生产凭据、完整留存周期与外部服务仍待复验 |

### 25F 存储与恢复

以下为分段隔离实例，未将不同测试账号描述成一次整栈注销。

| 存储 | A 处理前后 | B 与公共对照 |
|---|---|---|
| MySQL 8.0.36 | 34 个非空记录区至 0，刷新令牌、识别预览、下载许可均 0。提交后迟到写入失败。保留必要任务、审计及依法留存例外 | B 的 34 区仍非空，独立恢复轮公共分类 2→2 |
| 原生 PostgreSQL 16.2 + pgvector 0.6.2 | 私有向量 1→0，连续两次清理后重放更高版本仍 0。另以非超级、无 BYPASSRLS 的临时角色测试，未设 owner 读 0、设 A 后 A 为 1、B 为 0，删除 B 影响 0、无 TRUNCATE 权限，回滚 | B 的向量 1→1，公共知识向量 1→1。实际生产角色及连接池隔离未测 |
| Redis 7.4.2 | DB0 四个当前格式合成线程键 4→0，DB1 档案缓存 1→0，DB2 验证连通与公共键 | B 的线程、档案及公共对照各 1→1。非 Redis Stack 全组件，不推断旧无归属键已经消失 |
| OSS 替身 | 注入失败后记录 objects_unverified，重试后残留迟到对象 1，移动测试时钟后二扫 0 | B 保持 2，共享保持 1。SDK 回环 XML 校验版本与前缀，真实桶未测 |

在注销前用 mysqldump --single-transaction --hex-blob 取得合成快照，恢复到随机 phase24_restore_ 新库。禁外网业务，将现行注销回执和旧用户关联，事务锁定后按同一 close 顺序重放，仓储查询 A 不存在、刷新 0、B 可查。仅演练 MySQL 单项清单，PG、Redis 和 OSS 清理另外验证。未验证整站恢复、跨地域备份、实际处理商删除。还原前必须先重放所有注销、撤回、分项删除，核对保全清单、高水位和历史凭证。详见[灾备手册](public-site-runbook.md)与[处理例外](phase-24-operations.md)。

### 25G 网关、资源和五项功能

- Docker CLI 28.5.1、Compose v2.39.4 仅解析隔离配置。模板预检返回 1，列出 26 项缺口。合成配置及配对测试证书返回 0，仍列人工复核项。基础及正式叠加 config --quiet 均退出 0。只有 frontend 映射 80、443，网络为共享 bridge，不能推定容器间有防火墙。
- Windows Nginx 1.30.8，测试副本改为回环 34967/34968、临时目录、本地 MIME、单 worker、回环事件流上游及一天自签证书。HTTP/HTTPS 分别 nginx -p ./ -c 对应文件 -t 成功，并实际启动。健康 200、合法重定向 301、异常 Host 421、内部路径 404、超限 413，验证 HSTS、相机、CSP、代理覆盖、先收到心跳再释放终态。合计 29 个事件共 4645 字节，查询、来源及伪造请求号标记不在访问和错误记录中。未测 Docker DNS、真实 TLS 信任链及网关与完整 Go 服务同进程链路。
- node --test log-archive.test.mjs 通过。合成 2027-08-31 至闰年 2028-03-01 未过期，另加 10 天后两段到期清理。185 天配置拒绝，低容量拒写且无分段，错误密钥和截断均拒绝，受损时清理未删除其他段，恢复原始密文后核验及过期清理成功。无法在本次运行观察六个月真实留存。
- 资源仅采本机小样本。两套网关各 2 并发共 8 个公开配置模拟请求均 200。重启后回归期间一次进程采样，MySQL、Redis、PG 主进程工作集约 256.3、12.4、20.5 MiB，累计 CPU 分别为 4.84、0.41、0.05 秒。PG 不含子进程。隔离 MySQL 多库目录、PG 数据目录、frontend/dist 逻辑大小约 299.56、38.19、37.24 MiB。不含完整模型、容器、云端数据和长期归档，不据此推算生产吞吐、并发或机器规格。
- [阶段 19 矩阵](phase-19-traceability.md)五项均复跑。TestJournalDesktop 验证混排、纠错和日历。TestPoseDesktop 验证三动作、拒绝、离页、报告导入与手填。TestCycleTwoWeeksMySQL、TestCycleDesktop 与 TestDailyDesktop 验证两周、4 次周期写和 3 次状态写。TestAgentsDesktop 与 TestMemoryBridge、TestMemoryDesktop 验证四处追问、依据、记忆纠正与隔离。TestCatalogMySQL 验证发布、搜索、教学、替代及下架。早期桌面测试使用合成身份，不能替代 20–24 真实登录测试。

## 4. 逐页提示与截图

TestTermsMySQL 在 1366×900、390×844 和 683×600 CSS 像素配 DPR 2 下检查提示、操作中心命中、Tab 与 Shift+Tab、全文链接、进入与关闭，外部请求和页面错误均 0。下列为本轮已复核的 10 个局部，合成且遮挡汇总。其余视口可按脚本重建。

| 页面位置 | 对照实际行为 |
|---|---|
| [聊天](phase-25/desktop-chat.png)和[引用追问](phase-25/desktop-ask.png) | 输入前说明 AI 局限、避免敏感资料及紧急求助。授权不足会限制新请求 |
| [计划](phase-25/narrow-plan.png)、[普通训练](phase-25/desktop-training.png)、[周历](phase-25/desktop-cycle.png) | 采纳前核对负荷和医嘱，开始前提示不适停止，预览不会自动采纳 |
| [姿态入口](phase-25/desktop-pose.png)和[相机](phase-25/narrow-camera.png) | 启动前说明本地视频、上送事件与评分局限，开启后提示退出取景区，暂停按钮可用，报告另有来源说明 |
| [饮食入口](phase-25/desktop-photo.png)、[上传确认](phase-25/desktop-upload.png)、[估算确认](phase-25/desktop-result.png) | 先告知再选图或取消，生活照另示用途。识别后可纠错，未知置信度需核对。手帐原文与 AI 草稿分开 |
| 法律与帮助、隐私与安全、管理端 | 保留五份历史及解释入口。成年声明非实名核验。撤回不等于删除，清空需验密。注销明确不可逆和外部复核仍在继续，工单按用户主动填写。没有以勾选替代安全审查 |

## 5. 复跑与恢复

1. 先读[共同要求](ai-prompts/compliance.md)。基线 Go 三项和前端四项通过，Python Ruff 通过、188 通过 9 跳过。专用 GOCACHE、UV_CACHE_DIR、pytest cache_dir。临时 MySQL 仅回环 34964、Redis 34965、PG 34966，禁止复用日常实例。预留 Vite 34942。数据库仅合成 A/B、ADMIN 与公共对照。新建 lefit_phase10_test、12、13、15、17、20、21 同名格式专项库，另建 phase22_blank、phase23_upgrade、phase24_test、phase25_blank。逐库设 LEFIT_DATABASE_DSN，启用 parseTime 和 Asia%2FShanghai，在 backend-go 执行 go run ./cmd/migrate up。phase25_blank 添加[19 的 fixture](phase-19-acceptance.md)账号。PG 先执行 uv run python scripts/pg_schema.py up。
2. 无新迁移。空库到 24 clean。额外 phase25_upgrade 空库 24→23，写入合成旧用户，再 24→23→24，全程 dirty=false，旧账号 1、确认 0、任务 0。仅在三张权利表为空的测试副本回退。正式回退须保留表、决策及新政策快照，优先向前修复，禁止恢复自动提权或含私密正文的日志。已删除的数据和已撤销的凭证不能靠版本回退恢复。
3. 各专项使用 LEFIT_PHASE编号_TEST_DSN，主库 DSN 指向 phase25_blank，LEFIT_REDIS_URL 用 DB1。LEFIT_PHASE24_LAB=1 与 LEFIT_RIGHTS_RESTORE=1 开启队列及恢复轮，仅供专用测试实例。LEFIT_AGENTS_PYTHON、LEFIT_MEMORY_PYTHON 指向 ai-service 虚拟环境，LEFIT_PG_DSN 仅回环。NODE_PATH 可解析 Playwright，LEFIT_CHROMIUM 指向匹配的 Chromium。逐包串行启用 LEFIT_ 前缀的 TERMS_BROWSER、ABUSE_BROWSER、PRIVACY_BROWSER、SAFETY_BROWSER、RIGHTS_BROWSER、JOURNAL_DESKTOP、POSE_DESKTOP、CYCLE_DESKTOP、DAILY_DESKTOP、MEMORY_DESKTOP、CATALOG_DESKTOP。LEFIT_TERMS_SCREENSHOTS 指向空的临时目录，避免覆盖阶段 20。浏览器权利轮关闭恢复开关，执行 go test ./internal/rights -count=1 -v，其他包按上表对应目录运行。
4. Python 集成设置 RUN_REAL_PG_TESTS=1、RUN_MEMORY_PG_TESTS=1、LEFIT_PHASE24_PRIVATE=1 以及回环 LEFIT_PG_DSN、LEFIT_AI_REDIS_CACHE_URL 指向 DB2。真实知识及意图评测不开启。禁止在非隔离库执行，测试会重建测试表、调整合成任务及写入测试键。

| 目录 | 最终逐条执行结果 |
|---|---|
| backend-go | `go build ./...`、`go vet ./...`、`go test ./... -count=1` 均退出 0，37 个含测试包。最终 GOFLAGS=-p=1，含每日状态浏览器、真实存储、记忆桥和恢复。其他浏览器独立复跑 |
| ai-service | `uv run ruff check .` 通过，`uv run python -m pytest` 196 通过、2 跳过，为 test_knowledge_eval.py、test_intent_eval.py |
| frontend | `npm.cmd run typecheck`、`npm.cmd run test`、`npm.cmd run lint`、`npm.cmd run build` 通过，22 文件 88 测试。保留 Vue 测试组件 router-link 解析警告和 Vite 大分块提示 |
| deploy | `python preflight.py` 默认预期非零。用独立 COMPOSE_ENV_FILES 和项目名运行 `docker compose config --quiet` 及 `docker compose -f compose.yaml -f compose.public.yaml config --quiet`。Windows PATH 加入 nginx、openssl 后 `python test_gateway.py`，另运行 `node --test log-archive.test.mjs`，均通过 |

中途失败已单列处理。Go 编译遗漏 slog 导入已补。旧授权脚本、记忆桥、举报定位、测试图和记忆重试时序更新后复测通过。PGlite 两项连接中断，换到原生 PG 16.2 后通过。TestDailyDesktop 曾以 0xc0000409 退出，单包与最终串行全量均通过，退出根因未证实，不能据此断言并行稳定。工作会话恢复后隔离库重启，复查通过，最终已关闭三个测试监听并清理项目内一次性隔离库目录。复跑须重新初始化。

## 6. 发布前仍需逐项确认

| 现场项目 | 独立判定与复验 |
|---|---|
| 登录 | **实测通过**。本地真实密码校验、普通与管理授权、刷新和失效。生产域名 Cookie、浏览器 HTTPS 和公开邮箱收发**未测** |
| 模型 | **仅模拟通过**。真实文本、视觉、向量服务**未测**。取得授权后以隔离额度和合成标记重验到达次数、拒绝、撤回、审核、计费和超时 |
| OSS | **仅模拟通过**。真实私有桶、STS、CORS、版本和生命周期**未测**。用获准测试桶复测跨人拒绝、超时、迟到件和二扫 |
| 相机 | 浏览器和虚拟设备**实测通过**。真实设备、真人姿态、语音**未测**。按[动作限制模板](pose-limitations.md)逐设备、机位、动作核对 |
| 原生 PG | **实测通过**。本机 16.2、向量扩展、私有清理及受限角色对照。正式版本、权限、备份、连接池和 Redis Stack 模块待复验 |
| 生产证书和网络 | 测试证书**实测通过**。正式证书签发、链、续期、Linux 容器 DNS 与完整内网隔离**未测**。在授权预发布环境验证 80/443 之外无入口、SSE、代理、HSTS 和恢复 |

**真实配置待填**。依[运行手册](public-site-runbook.md)核验站点主体、ICP、反馈时限、唯一域名、证书、数据库角色、管理员、独立随机密钥、Redis 访问控制、OSS 和模型参数。实际字段级加密、卷与备份加密、归档采集与异地防删除、完整周期和容量告警仍无生产证据。未核实前保持外部用途关闭，不能视作具备无条件上线条件。

**协议与适用义务待核实**。按[数据地图](privacy-data-map.md)、[评估草稿](privacy-impact-assessment.md)核查实际签约主体、受托或独立处理、服务区域、训练复用、转委托、删除回执与跨境。参考[个人信息保护法](https://www.cac.gov.cn/2021-08/20/c_1631050028355286.htm)、[跨境规定](https://www.cac.gov.cn/2024-03/22/c_1712776611775634.htm)、[民法典](https://www.court.gov.cn/zixun/xiangqing/233181.html)、[生成式人工智能服务管理暂行办法](https://www.cac.gov.cn/2023-07/13/c_1690898327029107.htm)、[深度合成规定](https://www.cac.gov.cn/2022-12/11/c_1672221949354811.htm)和[标识办法](https://www.cac.gov.cn/2025-03/14/c_1743654684782215.htm)复核适用范围、显隐式标识、投诉及医疗边界。日志、事件分级和适用时限见运行手册。未取得正式合同、实际安全评估、备案核验证据或法律审查意见。

交接仅涉及现有 /api/v1、确认版本、权限和清理状态、运维配置及回归脚本。未新开日志下载或管理端口，未进入后续阶段。
