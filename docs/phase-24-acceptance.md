# LeFit 阶段 24 验收记录

2026-12-19，Windows 本地隔离。依据[共同要求](ai-prompts/compliance.md)和[任务书](ai-prompts/24-data-rights.md)。只执行本批，未运行 UI 任务书、发布或操作真实账户、生产库、云资源和真实 .env。公开注册保持开放。未发送邮件。没有 Git 元数据，按文件和实测行为记录变更。

## 验收结论

| 编号 | 目标 | 结果 |
| --- | --- | --- |
| 24A | 本人导出、申请和处理、归属及分项操作 | **实测通过**。真实 Gin、鉴权和隔离 MySQL、Redis、两种尺寸浏览器。合成业务记录，真实媒体下载和客服收件**未测** |
| 24B | 密码、并发、旧凭证、迟到、故障和恢复 | **实测通过**。密码、并发事务、旧访问与刷新凭证、旧标签页、索引迟到、队列持久化和重入。签名窗口、失败注入、重建 worker 实例为**仅模拟通过**。真实 STS 和进程被强杀**未测** |
| 24C | 分库计数、B 和公共资源、恢复重放 | MySQL、Redis、带 pgvector 的 PGlite 和合成 MySQL 备份恢复**实测通过**。OSS **仅模拟通过**。原生 PG16、真实云端、处理商、备份生命周期和整站灾备**未测**。Docker 容器网络检查**受阻** |

不据此认定所有存储已删除或满足发布条件。数据库、浏览器、Python 和对象存储测试分段进行，未把替身当作真实供应商。

## 前置及变更文件

核对 README、阶段 19 验收及 API、21–23 验收、000001–000023 up/down 及隔离库实际字段和外键。原有 Go Auth 每次回查用户、刷新校验状态、用户停用撤销刷新令牌，隐私中间件及内部请求已有授权版本，聊天、上传和索引已有部分重查。原有前端提供分项授权、邮件入口和记录管理。新能力如下。

| 文件或目录 | 本批变化 |
| --- | --- |
| [数据地图](privacy-data-map.md)、[操作手册](phase-24-operations.md)、README、[错误码](error-codes.md) | 先补定位、依赖、清理及核验顺序。新增受理、留存、处理商、备份与重放流程 |
| backend-go/migrations/000024_rights.up.sql、.down.sql | 新增工单、每人一项限时下载许可和不随账号级联删除的清理任务。无历史迁移改动 |
| backend-go/cmd/api/main.go、resources.go，internal/rights/{routes,export,cleanup,rights_test}.go | 增加限流、公私分离的路由、受限审计、固定字段导出、注销事务、队列租约、重试和复核。用户入口在确认拦截前，拒绝新政策也能行使权利。管理员经过真实身份及 ADMIN 校验，独立事务内记录成功操作，不写请求正文 |
| internal/auth/public.go、handler/handler.go、privacy_test.go，terms/terms.go，privacy/{gate,locations}.go，memory/{router,worker}.go，file/service/service.go | 公布反馈配置、升级政策确认、清 Cookie 和浏览器缓存。旧批量清空入口拒绝绕过密码。授权复核和派生写入同时检查账号有效，签发前后及记忆队列增加保护。复用 chat/service/stream.go、memoryqueue 原来调用或依赖的授权与版本逻辑 |
| internal/ai/memory.go，internal/platform/ossstore/{store,sweep,sweep_test}.go，ai-service/app/api/routes_memory.py、app/retrieval/memory.py、tests/test_rights.py | 增加内部清理调用、PG 事务锁及空标记、逐线程清理、STS 限前缀版本核扫和 SDK 测试 |
| frontend/src/components/legal/{RightsPanel,ContentOrigin,LegalArticle}.vue、components/FileImage.vue、views/user/{PrivacyView,ProfileView,MemoryView}.vue、views/admin/AdminDashboardView.vue、layouts/{UserLayout,AdminLayout}.vue、stores/auth.ts、main.ts、legal/site.ts、frontend/scripts/rights-desktop.cjs | 复用隐私页、档案和管理端。同一工单面板，AI 结果旁保留邮件选项，提供站内入口。会话退出跨标签同步，撤销下载对象 URL，沿用图片选择及聊天组件卸载回收。仅工单仪表盘适配窄屏 |
| .env.example、deploy/.env.example、deploy/compose.yaml | 公开配置 LEFIT_SITE_FEEDBACK 与原 LEFIT_SITE_EMAIL 配合；未配置时不虚构时限。隐私政策 2026-12-19.24 保留历史快照，现有分项授权用途仍用 2026-12-18.22 |

## 24A 归属与申请

- TestRightsLab 以合成 A/B 普通用户和 ADMIN 建立记录。A 下载解析得到 34 个非空记录区，逐区核对；含生成来源、引用、姿态、组次、周期、图层、确认和授权。排除 B 的邮箱及工单、哈希、线程号、对象键。TestProjection 还检查嵌套卡片敏感字段和大整数。B 用 A 的下载回执 409，过期后 A 下载 409，页面撤销后下载按钮消失。文件走本人原记录或 GET /files/{id}/url 的短签名，副本只列清单。
- A 提交误判申诉，重复提交 409，B 收件列表无此项，B 操作管理接口 403。ADMIN 跳过受理直接答复 409，受理和答复各 200，本人可读答复。按工单目标核对两条成功写审计，管理端查阅另记。手工重试、记录复核、回执反查均有受限入口；无公开按编号读档。
- B 请求删除 A 的指标 409，A 删除本人指标 200，B 的指标仍为 1；A 撤回 health，训练仍为 1。另一个独立用户撤回后错误密码清空被拒，正确密码清空后记忆正文为空、deleted=1 且待清理，训练仍为 1。旧 POST /memories 的 clear 在分项授权上下文中返回 403，旧测试曾预期 200，已改为断言阻断且内容未变，并在新接口实测授权撤回后的正向操作。
- Chromium 1366×860 和 390×860 均实测账号登录、键盘、刷新、返回前进、提交申诉、另一浏览器上下文管理员受理答复、用户回查、错密恢复、下载解析、撤销和注销。两端页面宽度未超过视口。两轮非回环请求计数均为 0，未向真实邮箱或模型发请求。初测发现操作选择器缺精确标签、格式化后内联事件编译失败、管理员窄屏溢出，补标签、独立函数和局部样式后重跑通过。脚本 require 导入的 lint 错误已修复。

## 24B 冻结与补偿

- 连续 5 次错密 401，第 6 次即便正确也为 429。管理员请求自行注销 403，指定 user_id 400。管理员停用对照用户产生 0 个注销任务，status=0 的账号仍存在。最终恢复轮两个并发注销请求分别为 200 和 403，同一 owner 仅一项任务。已签发 Access Token 随后为 401，刷新服务拒绝旧令牌。旧标签页跳登录、刷新后无隐私面板。旧处理上下文检查失败，迟到插入会话因外键失败。
- 在同一事务锁定唯一 USER、核验当前密码，保存回执、内部编号、环境及线程定位。校验专属路径和跨人关系，按 RESTRICT 依赖硬删周期、训练、聊天、文件等，再删用户并级联其余业务、令牌及许可。任何失败回滚，提交后没有可继续写入的用户根行。账号删除不可逆。对象路径由限定前缀覆盖，包括未登记暂存件。旧路径无法核实不提交。后台操作重新检查状态，无法收回已发送给客户端或第三方的内容。
- 步进测试注入对象存储失败，MySQL 只记 objects_unverified。管理员重试，新建 worker 实例读取同一持久化状态，首扫后模拟凭证仍有效，迟到对象 1 个。窗口内再跑未提前进入复核。仅对合成任务移动 rescan_at 和 due，复扫至 0，重复执行不影响 B 和共享项。累计四次调度后进入 review，线程清单清空。人工复核及按回执核对 reviewed 通过。未真实等待 65 分钟。TestVersionsAndPrefix 使用真实 OSS Go SDK 访问回环 XML 替身，核对历史版本与删除标记各一个，前缀 7 与 70 隔离。
- 下载不落服务端临时文件，过期许可由 worker 回收。本人身份与有效许可在下载前、分区及每 32 行和结束时复核，撤销或中断后的残缺 JSON 不作为有效副本。大文件前端仍占用内存，未压测超大数据、长下载断网以及真实在途聊天和上传同时注销的全部时序。

## 24C 分存储证据

| 隔离存储与条件 | A 前 → 后 | B 和公共资源 |
| --- | --- | --- |
| MySQL 8.0.36 最终恢复轮 | 34 个非空导出区 → 0 个；用户、令牌、预览和许可无残留。引用、事件、图层、快照等按真实级联外键随根删除 | 34 个区仍非空，公共器械分类 8 → 8。所有测试轮追加合成数据，分类累计数会变 |
| PG 协议、PGlite + pgvector | 私有带向量行 1 → 0，保留 id=0 无内容标记；两次清理后分别重放更高版本仍为 0 | B 私有向量 1 → 1，kb_chunks_v1 合成公共向量 1 → 1。非原生 PG16，未验证生产 RLS 角色 |
| Redis 7.4.2 DB0 | 按当前 LangGraph 命名构造 4 个本人线程键 → 0 | B 线程对照 1 → 1。实测 Redis 键，未接 Redis Stack 搜索模块 |
| Redis DB1 | 本人档案缓存 1 → 0，真实限流窗参与测试 | B 档案缓存 1 → 1 |
| Redis DB2 | 当前个人检索与嵌入绕过公共缓存，未造可误认的个人键 | 公共对照 1 → 1。仅检查连通与对照存续，历史无归属散列需按手册核查 |
| 模拟 OSS | A 3 → 失败保留 → 迟到 1 → 0 | B 2 → 2，公共 1 → 1。没有测试真实密钥、桶、分片或生命周期 |

独立 MySQL 备份演练在注销前用 mysqldump --single-transaction --hex-blob 导出合成库，在新建 phase24_restore_ 随机后缀库恢复。保持不对外服务，取当前注销回执，锁定旧账号后重放同一删除逻辑，A 仓储查询返回不存在、刷新凭证 0，B 查询成功。未恢复真实数据。各轮测试库累计抽查，注销任务联查用户和刷新令牌均为 0；浏览器轮只测到受理，不启动外部 worker，未把未执行的外部任务计为清完。

## 接口交接与浏览器操作

所有相对路径前缀 /api/v1，原 Bearer、X-Request-ID、响应封装和 SSE 终态不变。以下值是字段示例，密码只从当前输入框取得，不写入日志。限制未知字段，JSON 请求最多 8192 字节。

| 方法、路径 | 示例及约束 |
| --- | --- |
| GET /public/site | 无需登录，展示 email 和 feedback。账号不可用时从 /legal/privacy#contact 申请或持回执咨询 |
| POST /rights/tickets | {"kind":"appeal","body":"请复核我提供的内容编号"}。kind 可为 complaint、report、appeal、privacy。1–1000 字，每人 10 分钟 5 次，未办结或刚答复一天内同类同内容拒绝重复 |
| GET /rights | 本人最近 100 件及有效许可。工单返回 id、state、reply 和时间，顺序 received → processing → answered |
| POST /rights/actions | {"action":"export","confirm":"export","password":"<当前输入>"}。action 与 confirm 必须一致，10 分钟最多 5 次验证。metric、condition、journal 另带本人记录 id。clear 清空长期记忆，close 注销并返回随机 receipt。清空与撤回分别处理 |
| POST /rights/download、DELETE /rights/export | 前者请求 {"receipt":"<本人许可>"}，仅当前用户可用，10 分钟内有效，可再次下载，申请新许可取代旧许可。后者立即撤销。下载数据为 data.format=lefit/1、records、origin、media、complete。按需分区读取，非同一时间点快照 |
| GET /admin/rights、POST /admin/rights/{id} | 管理端只显示待办。{"action":"accept"}、{"action":"answer","reply":"已核实并说明处理范围"}，答复 1–1000 字。任务用 retry 或 review。POST /admin/rights/lookup 接收 receipt，仅返回阶段 |
| POST /internal/v1/memories/purge | Python 仅接受经内部密钥认证的 Go 请求，字段 user_id 和 threads，每批最多 50 个 UUID。失败重试，不传个人文本 |

浏览器从个人中心「隐私与安全」进入，先查阅政策、修改档案或选择用途。申请导出后下载核对，分项删除时从副本取得记录 id。投诉或申诉只填必要说明，管理端仪表盘处理后点「刷新进度」。注销前先保存副本和需要的工单记录，核对不可逆提示后确认，保存回执。不可使用失效凭证读档。

## 复跑、升级与恢复

- 基线 Go build、vet、test 及前端四项通过，Python Ruff 通过，187 通过、8 跳过。默认 uv、Go 缓存存在权限问题，改用本轮私有目录的 UV_CACHE_DIR、GOCACHE 和 pytest cache_dir。最终 backend-go 逐条执行 go build ./...、go vet ./...、go test ./... -count=1，均退出 0。含独立 phase22_blank、phase23_upgrade 的 TestPrivacyMySQL 和 TestSafetyMySQL 回归。ai-service 执行 uv run ruff check .、uv run python -m pytest，189 通过、8 跳过，包含本批私有存储用例。frontend 执行 npm.cmd run typecheck、npm.cmd run test、npm.cmd run lint、npm.cmd run build 全通过，22 文件 88 测试，仍有 Vite 大分块提示。
- 仅一次性回环环境。MySQL 34964 使用独立初始化、仅限本机的临时 root 空口令实例，Redis 34965 独立无持久化。禁止将这些测试指向日常库。为 phase24_test、phase24_upgrade、phase22_blank 和 phase23_upgrade 分别设置进程 LEFIT_DATABASE_DSN 并从 backend-go 执行 go run ./cmd/migrate up。测试 DSN 启用 parseTime=true、loc=Asia%2FShanghai。空库至 24 clean；升级库先在原源码升至 23，插入旧账号，24 → down 1 → 23 → up → 24 均 dirty=false，旧账号 1 → 1。回退只可在三张新表为空的测试副本执行，保护检查阻止丢失申请及任务。回退不能恢复删除内容、令牌或已发请求。有新记录时保留表，向前修复。
- backend-go 设置 LEFIT_PHASE24_LAB=1，执行 go test ./internal/rights -count=1 -v。LEFIT_RIGHTS_RESTORE=1 单独运行备份轮，需 mysqldump、mysql。取消该开关后另设 LEFIT_RIGHTS_BROWSER=1 重跑，NODE_PATH 能加载 Playwright，LEFIT_CHROMIUM 指向本机 Chromium，Vite 34942 空闲。浏览器轮和队列轮分开执行，测试会变更隔离库内其他合成任务的到期时间。旧授权、安全集成分别使用 LEFIT_PHASE22_TEST_DSN、LEFIT_PHASE23_TEST_DSN 对应上述隔离库。
- ai-service 下在 34966 启动一次性 PG 协议实例，本轮使用 @electric-sql/pglite、pglite-pgvector 和 pglite-socket，先执行 0002_personal_memory.up.sql，测试自行按 0001 模板建公共表。LEFIT_PHASE24_PRIVATE=1，执行 uv run python -m pytest tests/test_rights.py。未开真实模型评测。PG 不加新表，仅保留 id=0 特殊行，旧 Python 不认识屏障，须同时更新并先排空旧进程。
- deploy 用官方独立 Compose v2.39.4、隔离合成必填项执行 docker-compose --env-file <测试文件> -p lefit24test config --quiet，退出 0。未安装可用的 docker CLI 与容器网络。Windows Nginx 1.30.8 对两份配置副本分别执行 nginx -p ./ -c nginx.conf -t 和 nginx -p ./ -c nginx.https.conf -t 均成功。副本仅替换日志、PID、mime.types、测试证书路径及回环 34967/34968 监听，使用一天 localhost 自签证书，未启动站点。

## 依据及保留问题

核对[个人信息保护法第四十四至五十条](https://www.cac.gov.cn/2021-08/20/c_1631050028355286.htm)、[网络数据安全管理条例第二十三、二十四条](https://www.cac.gov.cn/2024-09/30/c_1729384452307680.htm)、[生成式人工智能服务管理暂行办法第十一、十五条](https://www.cac.gov.cn/2023-07/13/c_1690898327029107.htm)及[网络安全法](https://www.cac.gov.cn/2025-12/29/c_1768735112911946.htm)。实际适用范围、服务协议、联系窗口、反馈时限、留存期限及处理商删除回执仍需运营者逐项核实。旧系统中无法定位的线程、过期键、跨域缓存和不可即时删除副本按[人员手册](phase-24-operations.md)处理，不能凭复核按钮推断已销毁。交接范围仅为以上接口、版本和实测记录，未执行后续阶段。
