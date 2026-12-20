# LeFit 阶段 19 验收记录 · 桌面今日工作区

2026-12-16 实测，2026-12-17 完成交接。Windows 中文桌面。依据[阶段 19 任务书](ai-prompts/19-desktop-acceptance.md)、[阶段 18 记录](phase-18-acceptance.md)及阶段 09–17 已有接口和测试设施。根目录无 Git。用改动前后 SHA-256 清单核对源码，排除依赖、密钥、构建产物、缓存和隔离数据库。没有更改旧迁移、历史验收记录或部署配置。

**结论**　五项功能的隔离链路和故障场景通过。浏览器使用实际 Vue、Gin 与合成身份。聊天联调用 FastAPI，业务事实来自隔离 MySQL。外部模型、真实账号续期、OSS、真人和音频设备没有纳入通过结论。未运行下一阶段。

[五项需求与实现位置](phase-19-traceability.md) · [接口与字段](phase-19-api.md) · [SSE](sse-events.md) · [错误码](error-codes.md) · [姿态局限](pose-limitations.md)

## 1. 使用与复验

1. USER 登录进入「今日」。空档案点「填写必要资料」，填性别、出生年份、身高、当前体重、经验、目标、每周天数和单次时长。选填区可跳过，也可直接回到今日。保存后在「训练档案」核对，返回「今日」可咨询计划。
2. 「饮食与手帐」顶部选择食物照，补充描述、改份量、确认打卡。日页内另选生活照，自动排版，编辑正文与文案并保存。刷新后从月历选回同一天。生活照、文字和重复贴纸都不增加热量。点「追问 AI」核对当天已确认的饮食与结束训练。
3. ADMIN 在器械管理页发布已有审核材料。USER 进入「器械库」，搜索名称或别名，点目标肌群，查看步骤和关联动作，查找替代，点「追问 AI」。返回后保留筛选。下架后重新搜索应消失。
4. 「AI 助手」生成并采纳计划，在「训练周历」选择起始日期和训练日，确认排期。进入当天安排，按当前版本开始。也可从「今日训练」开始自由训练。在已关联的深蹲、俯卧撑、平板支撑动作进入姿态教练，手动开启相机，结束后核对报告，确认导入。拒绝相机可返回本次动作填写次数或秒数。
5. 次日在「今日」填写状态，若有提案点「核对差异」。可原地追问后再接受或拒绝。符合条件时可撤销，已开练的历史不随新提案改写。用「前一天」「今天」回看，训练周历可查周复盘。
6. 已保存手帐、已发布器械、完整有分的姿态报告和待确认差异均可原地追问。Tab 定位，回车打开，Ctrl+Enter 发送，也可停止或重试。问题可编辑，默认问题直接核对事实。返回原页保留表单和位置。聊天历史保留已发送的问答。

## 2. 流程与修复

| 用户流程 | 页面 | 公开 API，省略 /api/v1 | 事实来源与本轮修复 |
|---|---|---|---|
| 确认下一步 | HomeView、DailyCard、ProfileEditView | GET /profile、/daily-state/:date、/workouts、/cycles | 共用档案读取。去掉预填的身体数据，恢复贴纸风格，读取失败可重试。优先暂停核对，其后为进行中、当日提案、已完成、建档、无计划、排期或休息等分支 |
| 日页预览 | HomeView、JournalEditor | GET、PUT /food/journal/:date | 只展示已保存页面，正文最多预览 60 字。热量来自状态的日汇总。日页外层增加 page_id，避免客户端指定写入主键 |
| 当前调课 | CycleView、DailyCard | GET /cycles | 截图检查发现问卷与排程可能分别提示沿用和调整。现在待确认时展示周历原因和差异入口，暂停优先。未来提案可按实际排程日期跳转 |
| 追问 | ResourceAsk、EvidencePanel | POST /chat/sessions、/chat/sessions/:id/messages | 本人身份取自认证上下文，重新查询已发布目录、本人日页、完整报告和有效排程。闭合弹窗停止生成。按账号及详情 ID 重建，忽略迟到响应 |
| 刷新与返回 | UserLayout、DailyCard、ProfileEditView | 复用原刷新机制 | 窗口恢复焦点及保存状态后重读。编辑时保护输入。问卷、档案与手帐有未保存提醒。以上海日期切日，历史回看不显示今日主操作 |

引用请求样例如下。每次新问题用新的 UUID。网络重发只复用同一内容和引用。会话历史本身仍可回看。

```json
{"message_id":"ee596765-0671-4ec8-9200-1d1f467532cb","content":"这份记录有哪些需要核对的地方？","resource":{"kind":"pose","id":12}}
```

仅 USER 可使用聊天。日页引用另带 version，调课用排程 ID 和当前 key，器械用发布 ID。Go 只向内部聊天服务传递 kind、id、date、summary。问题和私人详情不写 URL。默认核对无需生成模型，自定义解释走通用回答，显式风险优先。普通引用回答不允许创建计划，依据必须与该资源类型、日期以及适用的报告 ID 一致。资源错误使用 1001，UUID 冲突使用 2014，错误结果使用 3004。

## 3. 场景与证据

| 验收项 | 判定与本轮实测 |
|---|---|
| 今日、建档与切换账号 | **通过**。TestAgentsDesktop 在 1366×768、1920×1080 和 1093×614 CSS 视口核对无横向滚动、首页相机调用为 0。中断首次档案读取后回车重试。第二个身份刷新后无第一人的正文与 300–350 千卡，空白八项保存后档案显示 45 分钟，首页进入无计划分支。next.test.ts 另测休息、暂停、进行中及已完成 |
| 一日一页 | **通过，离线上传替身**。TestJournalDesktop 固定 2026-12-07，合成 PNG 和两份独立文件，测试视觉先追问再返回米饭。100 g 的 120–140 kcal 改 150 g 后得到 180–210，确认一条。生活贴纸未新增识别请求，排版、编辑文案、保存 v1、刷新、切日和月历回看保持 180–210。TestJournalMySQL 验证引用与版本冲突。追问返回保留未保存正文，取消离开仍可编辑 |
| 实时姿态 | **通过，合成动作**。TestPoseDesktop 使用 Chromium 虚拟摄像头，阻断模型后重试本地推理。合成点验证深蹲 1 次改成 2 次后导入，刷新不再提供重复输入。侧面俯卧撑提示下放幅度不足且没有肘外展事件，捕获语音请求。支撑有效时长大于 1000 ms 并导入。拒绝权限后手填 6 次完成。TestPoseImportMySQL 与 TestPosePlankAndDegradationMySQL 检查同来源重放、秒数、降级、越权与结束训练统计 |
| 动态周期 | **通过**。TestCycleTwoWeeksMySQL 从合成待采纳模板实际采纳并排程，首场 4 组，次日提案 2 组。拒绝、状态变化、接受、过期及冲突检查通过。周复盘 2 场共 6 个有效组，下一场 3 组，后续复盘维持，旧计划 JSON 和首场快照不变。TestCycleDesktop 实际点选排期、重试、接受、撤销、再接受并开始 |
| 多 Agent | **通过，事实回答及离线生成**。TestAgentsDesktop 同一用户连续询问上周实际训练、早餐、上次深蹲与调课。回答排除热身为 3 个有效组、早餐 300–350 千卡且不能推断全天、有效报告膝内扣、调课未改计划。test_stage18.py 覆盖综合建议、风险优先、知识命中与无命中。test_stage19.py 检查自由追问、指定报告、角色隔离和风险路由。TestMemoryBridge 在真实 SQL 和固定向量下核对偏好授权前后与跨人隔离 |
| 器械指导 | **通过，文字教学**。TestCatalogMySQL 启用 catalog-desktop.cjs 后完成管理员发布、按别名及胸肌搜索 3 件、步骤、徒手候选、返回、下架到 2 件。接口继续检查替换条件、草稿、旧计划兼容。其余样本下架后用户与内部工具检索为 0。步骤图访问模拟失败 |
| 故障与隔离 | **通过，已列路径**。TestResourceWire 拒绝引用内伪造 user_id 与 summary。TestResourceMySQL 用两个实际测试用户核对私有三种引用、降级、版本、过期键、下架与 UUID。管理员聊天 403。独立模块测试覆盖饮食、手帐、训练、周期、状态、姿态和记忆。模拟 401 后重发成功，首次聊天历史断网、姿态掉线重发、问卷写失败、模型不可用、索引尚未同步及缓存版本变更都有回归。未对所有接口进行穷举 |
| 并发重放 | **通过，限定样本**。TestNutritionHTTPMySQL 同一确认请求 8 路并发返回同一 ID，TestConcurrentDailyMySQL 两路写入一成功一冲突且版本为 1，周期竞争只有一次生效。资源消息另测顺序幂等。未测多机高压或真实 Redis 分布式锁 |

## 4. 运行命令与结果

基线先执行 backend-go 的 `go test ./internal/chat/... ./internal/workout ./internal/daily -count=1`，相关包通过，未开启的外部测试不计。ai-service 执行 `uv run python -m pytest -q -k stage18 -p no:cacheprovider` 为 15 通过。frontend 的 `npm.cmd run test` 为 20 文件 83 项通过。

| 工作目录 | 命令 | 最终结果 |
|---|---|---|
| backend-go | `go build ./...`、`go vet ./...` | 均退出 0 |
| backend-go | `go test ./... -count=1` | 32 个测试包通过。最后补充器械桌面和未知字段测试后再次运行 `go test ./... -count=1 -json` 统计顶层 319 通过，10 跳过，均为 Redis 相关 |
| backend-go | `go test ./internal/workout -run 'TestResource\|TestAgentsDesktop' -count=1 -v -timeout 130s`、分别指定 TestPoseDesktop、TestJournalDesktop、TestCatalogMySQL | 单独调试后联合通过。最终合跑手帐 7.84 秒、器械 7.49 秒、状态 6.15 秒、周历 4.55 秒、姿态 34.34 秒、记忆 6.69 秒、聊天及首页 21.81 秒，记忆双服务 9.60 秒 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest` | 162 通过，3 跳过，54.13 秒。含 PG 用例。真实意图评测、知识评测、Redis 跳过 |
| frontend | `npm.cmd run typecheck`、`npm.cmd run lint` | 均退出 0 |
| frontend | `npm.cmd run test` | 21 文件 84 项通过 |
| frontend | `npm.cmd run build` | 通过，主 JS 2207.53 kB，gzip 703.17 kB。仍有大包警告 |

修复了默认 Go 缓存权限、MySQL 临时路径初始化、pytest 缓存路径、Lint 空格和缩进问题。浏览器测试首次运行发现页面跳转前取址、文件替身缺少删除导出和步骤图占位导致文字定位失败。已改为等待目标控件、补齐替身接口并在步骤列表断言，最终联合回归通过。

## 5. 复跑环境、迁移与恢复

**数据库迁移通过。** 本轮 MySQL 8.0.36 临时实例仅监听 127.0.0.1:34919。phase19_blank、lefit_phase10_test、lefit_phase12_test、lefit_phase13_test、lefit_phase15_test、lefit_phase17_test 六个空库执行 up 均为 version 20、dirty=false。另用 phase19_upgrade 从仅含 1–19 的迁移副本安装到 19，写入合成用户及 v2 手帐，恢复原迁移目录执行两次 up，均为 20、dirty=false，原正文与版本匹配行数为 1。TestAgentFactsMySQL 还验证旧计划消息 JSON 可读。未执行生产迁移或恢复。

阶段 19 无新 DDL。PG 使用回环 34920 的 PGlite 0.6.3、PostgreSQL 19 WASM 与 pgvector，初始化 kb_chunks_v1、personal_memory_v1。内存服务进程切换时在专用 PG 测试连接执行 DEALLOCATE ALL 避免复用预编译名称。已关闭临时服务并清理本轮 MySQL 目录。

**恢复办法。** 保留 000020、PG v1 和 chat.v1。升级时先更新 Python，再更新 Go，最后切换前端。若退回阶段 18，先停用新前端并停止新引用发送，保留消息和全库备份，再一起恢复配套服务。旧端不会展示全部新依据，旧 Go 不能按新摘要复查重放。原消息仍保留。恢复新版后再启用新引用。无需 down，回退 000020 会丢失记忆数据。本轮验证了空库、旧行升级与重复 up，未运行旧二进制或整库灾备演练。

### 重放步骤

1. 在项目根目录按 [README](../README.md) 安装依赖。另准备专用空 MySQL 8、独立带 pgvector 的 PG、可由 Node 解析的 Playwright 和匹配 Chromium。示例只适用于本地一次性实例。按实际隔离环境设置 DSN，禁止连接日常库。下面变量名中的 TEST_MYSQL_PREFIX 为测试连接的用户与地址部分，例如本轮本地临时实例为 `root@tcp(127.0.0.1:34919)`。TEST_PG_DSN 使用形如 `postgresql://用户:密码@127.0.0.1:34920/专用库` 的测试连接。预先创建上述六个空库。若有真实服务评测或 Redis 开关，只对获准测试资源启用。
2. 在 PowerShell 中执行下列命令。本轮使用项目虚拟环境及已有 Playwright 安装，NODE_PATH 指向其 node_modules，LEFIT_CHROMIUM 指向 chromium_headless_shell-1248 的 chrome-headless-shell.exe。单独新开测试终端，避免变量影响正常启动。

```powershell
$root = (Get-Location).Path
$prefix = $env:TEST_MYSQL_PREFIX
if ($prefix -notmatch '@tcp\(127\.0\.0\.1:34919\)$' -or $env:TEST_PG_DSN -notmatch '@127\.0\.0\.1:34920/') { throw '请核对隔离库地址' }
$env:LEFIT_PG_DSN = $env:TEST_PG_DSN
$env:LEFIT_AGENTS_PYTHON = Join-Path $root 'ai-service/.venv/Scripts/python.exe'
$env:LEFIT_MEMORY_PYTHON = $env:LEFIT_AGENTS_PYTHON
$env:RUN_REAL_PG_TESTS = '1'
$env:RUN_MEMORY_PG_TESTS = '1'
$env:PYTEST_ADDOPTS = '-p no:cacheprovider'
foreach ($suite in 'DAILY','CYCLE','POSE','MEMORY','JOURNAL','CATALOG') {
  Set-Item "env:LEFIT_${suite}_DESKTOP" '1'
}
Push-Location ai-service
uv run python scripts/pg_schema.py up --table-version v1
uv run ruff check .
uv run python -m pytest
Pop-Location
Push-Location backend-go
$bin = Join-Path $env:TEMP 'lefit-phase19-migrate.exe'
go build -o $bin ./cmd/migrate
foreach ($phase in 10,12,13,15,17) {
  $env:LEFIT_DATABASE_DSN = "$prefix/lefit_phase${phase}_test?parseTime=true&loc=Asia%2FShanghai"
  Set-Item "env:LEFIT_PHASE${phase}_TEST_DSN" $env:LEFIT_DATABASE_DSN
  & $bin up
  if ($LASTEXITCODE) { throw '测试库迁移失败' }
}
$env:LEFIT_DATABASE_DSN = "$prefix/phase19_blank?parseTime=true&loc=Asia%2FShanghai"
& $bin up
Pop-Location
```

3. 在专用 phase19_blank 库首次运行时添加一行合成账号，供原有文件和姿态 SQL 测试使用。示例 SQL 为 `INSERT INTO users(username,email,password_hash) VALUES('fixture','fixture@example.invalid','!');`。其他夹具按用例生成独立用户。普通 PG 直接运行下列命令。若使用和本轮相同的嵌入式单会话适配器，在切换测试进程前完成上述预编译清理。

```powershell
Push-Location backend-go
go build ./...
go vet ./...
go test ./... -count=1
Pop-Location
Push-Location frontend
npm.cmd run typecheck
npm.cmd run test
npm.cmd run lint
npm.cmd run build
Pop-Location
```

4. 无数据库时可在未开启任何测试 DSN 或桌面变量的新终端运行前端测试及 ai-service 下的 `uv run python -m pytest tests/test_stage18.py tests/test_stage19.py -q`。跳过集成用例不构成验收证据。固定时钟取 TestResourceMySQL 的上海 2026-12-07 00:05 和 TestCycleTwoWeeksMySQL 的 12 月 7 日 10:00 起点。sample 生成 A、B 两个独立用户，agentFixtureAt 生成早餐、历史训练和姿态报告。浏览器身份用测试头切换，无登录密码。今日工作区与上周查询跟随运行时上海日期，固定样本另作边界验证。

## 6. 独立判定与限制

| 项目 | 判定及复验方法 |
|---|---|
| 真实 OSS / STS | 未验证。测试替换文件传输，使用合成图片和已就绪贴纸。授权测试桶另验跨域预检、直传、确认、签名过期及跨账号访问 |
| 真实文本、视觉和向量模型 | 未验证。直接事实路径、离线输出、异常映射和固定向量已测。获准后单独复核识别质量、来源、自由追问忠实度及费用 |
| 真实相机及真人 | 未验证。按[姿态记录模板](pose-limitations.md)分动作、机位、遮挡与帧率人工标注，核对误计漏计 |
| 语音 | 调用与去重替身通过。真实语音未验证。需在安装中文语音的浏览器核对可听性、静音、优先级和离页停止 |
| 登录、Redis、PG | 测试身份及模拟刷新通过。真实 JWT / Cookie、Redis、原生 PostgreSQL 16 和容器卷未验证。独立 Redis 可设置 LEFIT_REDIS_URL 复跑 Go，Python 另按 tests/test_cache.py 启用 |
| 迁移与并发 | 上述隔离升级、幂等和小并发通过。真实数据恢复、生产容量和跨进程竞争未验证 |
| 视口与草稿 | 两目标窗口通过，另用缩小 CSS 视口模拟放大，未操作系统级显示缩放。草稿只在当前页面内存中保留，主动放弃、强制刷新和会话失效仍可能丢失输入。首页各读请求不保证同一事务快照 |

## 7. 文件与交接

| 根目录 | 本轮变更 |
|---|---|
| backend-go | cmd/api/main.go，internal/ai/types.go，internal/chat/dto/stream.go，internal/chat/service/{service,stream,evidence}.go，internal/journal/page.go，internal/workout/{chat,chat_test,resource,resource_test,workout_test}.go，internal/checkin/nutrition_integration_test.go，internal/equipment/catalog_test.go |
| ai-service | app/agents/{general,evidence}.py，app/api/routes_chat.py，app/schemas/chat.py，tests/test_stage19.py |
| frontend/src | layouts/UserLayout.vue，views/user/{Home,ProfileEdit,EquipmentDetail,PoseReport,Cycle}View.vue，api/{journal,chatStream}.ts，composables/{useChatStream,useUnsavedWarning}.ts，types/chat.ts |
| frontend/src/components | daily/{DailyCard.vue,next.ts,next.test.ts}，chat/{ResourceAsk,EvidencePanel}.vue，checkin/{JournalEditor.vue,journal.test.ts} |
| frontend/scripts | agents-desktop.cjs、catalog-desktop.cjs、journal-desktop.cjs、pose-desktop.cjs |
| 文档 | README.md，docs/{architecture,data-model,sse-events,error-codes,pose-limitations,phase-19-api,phase-19-traceability,phase-19-acceptance}.md |

复用入口为 nextAction、DailyCard 的 loaded 事件、ResourceAsk、PrepareStream、ResourceFacts、validResourceResult、agentFixtureAt 和各桌面脚本。未扩展原五项需求之外的业务。
