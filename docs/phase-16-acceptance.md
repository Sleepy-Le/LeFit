# LeFit 阶段 16 验收记录 · 动态训练周期与可撤销调课

2026-12-16，Windows 中文桌面。依据[阶段 16 任务书](ai-prompts/16-adaptive-plan.md)和[阶段 15 验收](phase-15-acceptance.md)，沿用阶段 12 动作库、阶段 13 逐组训练、阶段 14 姿态证据、阶段 15 每日事实和 Python 禁忌规则。根目录没有 Git，使用修改前 SHA-256 清单核对源码。未执行下一阶段。

**结论**　隔离 MySQL 8.0.36、Go、Vue、离线 Python 和桌面 Chromium 验收通过。排程与建议由本人确认，旧采纳计划及已开始的训练目标保持独立。当前进阶规则只有文本，没有可验证的负荷上限，因此本阶段不加重。没有操作日常业务库或部署生产。

## 桌面复验

1. 登录 USER，进入「训练周历」。也可在 AI 助手的已采纳计划卡片点「加入周历」。没有计划时有生成入口。存在多份采纳记录时选择一份，核对编号、每次时长和周期周数。
2. 选择起始日期，勾选每周训练日，点「确认排期」。起始日可以是休息日。每七个上海自然日为一周。用 Tab、空格和回车切换日期、上一周、下一周、今天。没有排程的日期显示休息日。
3. 在首页填今天的状态，回到周历或点「刷新周历」。查看动作、组数、次数或秒数、休息和建议差异。展开「查看依据与有效期」。拒绝后相同输入不再展示。接受只改这一场。还可设为休息、跳过或改到周期内仍空闲的日期。
4. 未开始且未过期的安排可撤销最近一次接受、改期、休息或跳过，形成新版本。原日期已过去或已被占用时不能恢复。页底「变更历史」可展开操作及差异。跨标签冲突或网络错误点「重新加载」，先核对是否已经提交。
5. 今天点「按当前版本开始」进入原逐组训练，核对标题、周期版本和实际目标。刷新或浏览器返回后点「进行中 · 查看训练」继续。已有进行或暂停中的训练可从「今日训练」返回。训练开始后不再允许改期或撤销。结束训练仍使用原有效组、反馈、更正和统计流程。
6. 首周结束后查看最近一个已结束周期周的复盘。可执行的下周提案在对应日期逐场确认。点「结束周期」并确认后可选择其他计划，历史和已有训练继续保留。到期后也由本人结束，系统不自动切换到其他计划。

## 迁移与恢复

仅在授权测试库执行。设置进程变量 LEFIT_DATABASE_DSN，连接使用 parseTime=true 与 loc=Asia%2FShanghai，在 backend-go 运行 `go run ./cmd/migrate up`，输出版本应为 19、dirty=false。新版应用依赖 000019，先迁移后启动。

- 新增 000019_cycles.up.sql 和 down.sql。training_cycles 以生成列 active_owner 唯一约束每人一个未结束周期。cycle_slots 保存模板日、原周期周、日期、目标 JSON、状态、版本和唯一 workout_id，同周期日期唯一。cycle_events 记录本人操作、版本、时间及调整前后快照。没有修改旧迁移、计划 JSON、PostgreSQL 或 Redis 结构。
- 本轮独立 MySQL 仅监听 127.0.0.1:34616。phase16_blank 从空库 up 到 19。phase16_upgrade 在添加迁移前 up 到 18，加入合成用户及已结束训练。添加迁移后依次运行 `go run ./cmd/migrate up`、`go run ./cmd/migrate down 1`、`go run ./cmd/migrate up`，各次输出 19、18、19，dirty 均为 false。重升后该训练仍为 legacy、版本 2、计划 3 组。另四个专用集成库均从空库迁至 19。实测后正常关闭并清理本轮临时实例目录。
- down 1 依次删除事件、安排、周期，会丢失这三表内容。只在无新周期记录的隔离副本实测。已有真实数据时先停写、完整备份并在副本验证恢复。需保留历史可先回退应用并保留增量表，或在另一库恢复升级前快照，另保留版本 19 副本供对账。未实测生产恢复。

## API

沿用登录中间件、code、error_key、message、data、request_id。用户 ID 只取认证上下文，ADMIN 不获得跨用户权限。周期响应为 private, no-store。请求拒绝未知 JSON 字段、多份 JSON 和超过 16 KiB 的正文。

| 接口 | 主要字段与行为 |
|---|---|
| GET /api/v1/cycles | today、cycle（无活动周期为 null）、slots、按安排 ID 索引的 advice、review、notice、paused、history。读取不写事件 |
| POST /api/v1/cycles | plan_id、start_date、weekdays。返回本人新周期，含 id、end_date 和 minutes。必须是本人 adopted 计划 |
| POST /api/v1/cycles/actions | cycle_id、action。除 end 外需要 slot_id、version。accept、reject 需 key，move 需 date，undo 需 event_id。另支持 rest、skip、start。成功返回当前安排，start 含 workout_id，end 不使用返回的空安排 |
| GET /api/v1/workouts | 新增 active_cycle。启用时引导到周历，沿用自由训练入口。直接用旧模板启动同一活动计划返回冲突，避免绕过已确认版本 |
| GET /api/v1/workouts/:id | 原详情与 moves[].target，计划版本示例为 cycle:49/slot:394/v2。实际组继续由原 actions 接口写入 |

创建与操作请求示例，分别提交。编号按实际返回替换，日期须符合上海当天限制。key 必须原样回传，不接受浏览器传入的新目标。

```json
{"plan_id":31,"start_date":"2026-12-21","weekdays":[1,2]}
```

```json
{"action":"accept","cycle_id":49,"slot_id":394,"version":1,"key":"从 advice[394].key 读取完整摘要"}
```

```json
{"action":"move","cycle_id":49,"slot_id":395,"version":1,"date":"2026-12-30"}
```

```json
{"action":"undo","cycle_id":49,"slot_id":395,"version":2,"event_id":108}
```

下例为独立的时间缩短提案字段节选。省略完整摘要与不变的目标字段。

```json
{
  "kind":"daily",
  "key":"…",
  "input_version":"…",
  "rule_version":"adaptive-v1/daily-v1/contra-v1",
  "date":"2026-12-16",
  "expires":"2026-12-16",
  "before":{"scheduled":"2026-12-16","state":"pending","targets":[{"name":"旧版动作","sets":4}]},
  "after":{"scheduled":"2026-12-16","state":"pending","targets":[{"name":"旧版动作","sets":2}]},
  "reasons":["今天可用 15 分钟，计划 30 分钟，按时间比例精简额外组。实际用时需自行核对。"],
  "sources":["daily_states","training_cycles"]
}
```

- 日期格式 YYYY-MM-DD，起始日不早于今天。weekdays 不重复，周一至周日分别为 1–7。按 day_index 升序分配。模板为 1–7 天时每周勾选同样数量。8–14 天按所选星期跨周轮转，总日数须能容纳全部模板日。周期 1–52 周，拒绝重复或非法模板编号。改期保留 week_no、day_index 和最初内容来源。
- 安排状态为 pending、rest、skipped、started。开始后的 workout_status 取真实实例。version 从 1 起，接受和手动变更递增，拒绝只写审计。启动原子绑定当前版本。撤销使用原事件 before，当次也记录前后值，不能把版本号回拨。
- 写事务锁定本人用户行，操作使用可串行化隔离，重新计算输入和建议。输入摘要覆盖每日事实、相关周复盘、目录版本、可用器械、安排和周期。提案 key 还绑定规则、种类、结果及有效日。expires 是生成时上海日期，次日必须刷新，即使提案作用于未来。拒绝按相同 key 抑制。预览通过确定性计算复现，接受和拒绝记录完整提案。
- 参数非法 400，身份缺失走原登录校验，非本人资源 404，已有进行中训练 409 WORKOUT_CONFLICT。新增 [2050 CYCLE_CONFLICT](error-codes.md) 对应 409，包含版本、状态、日期占用、旧提案、风险阻断等情形。

## 决策和证据

- Python `load_default_rules` 导出版本、部位、动作和规则 ID，Go 构建时内嵌。修改禁忌文件后在 ai-service 执行 `uv run python -m app.rules.cycle` 并重建 Go。一致性测试检查导出结果。没有远程推理、模型文案或模拟模型结果。规则服务离线也可计算。导出不可解析时暂停调课与周期启动。
- 每日事实取阶段 15 的窗口。明显不适、有伤病或 active 限制优先暂停。酸痛命中禁忌词时暂停，其他酸痛先核对。问卷或伤病确认缺失时保留原安排并提示补填，不自动替换。本人仍可手动操作原安排，明确暂停时禁止周期启动。疲劳 3 或时间 0 时提示休息或改期。
- 计划没有标记可选动作。时间缩短按原组数乘可用分钟与计划分钟之比向下取整，至少一组。疲劳 2 或周减量每项少一组，至少一组。多项条件取较少组数，不叠加扣减。目标次数、秒数、RPE 不上调。器械按当天分类匹配已发布器械，复用阶段 12 Alternatives，取同模式、共同主肌群、可徒手或有可用器械且未在本次目标中的首个候选。无法核对时不猜替代。
- 最近完整周期周以起始日为界。review.finished / scheduled 是本周期实际完成场次与安排数，分母包括休息或跳过的原排程。facts 是同期本人全部训练、饮食、姿态、问卷。主观反馈使用有效组 RPE 和手填疲劳，不解析自由文字。至少完成一场周期训练且至少两天反馈疲劳、均值达到 2 时给出减量方向。其他情况维持。只对仍未开始的目标给出可执行差异。
- 姿态比较限正常结束、会话与报告完整且有分的同动作相邻有效报告，视角和规则版本必须相同。连续出现同一问题只提示复习，不从单一质量分推断强度。饮食声明沿用食物版本失效机制，只展示覆盖度，不能由一次漏餐或缺失记录推断减量。上述轮转、比例和疲劳阈值为工程假设，未经专业量表或真人训练验证。

## 实测结果

以下为合成测试数据。固定时钟测试通过真实 MySQL、Go 业务服务和阶段 13 读写接口执行，未启动模型。表中周期、安排及动作编号来自本轮最后一次专用测试的数据库查询。

| 输入与依据 | 调整前后 | 最终执行 |
|---|---|---|
| 12 月 7 日首日无问卷，完成后补记疲劳 2 | 保留 4 组 | cycle:49/slot:393/v1，完成 4 个有效组 |
| 12 月 8 日可用 15 分钟，计划 30 分钟。先拒绝，再更正问卷并确认 | 4 → 2 组 | cycle:49/slot:394/v2，完成 2 个有效组 |
| 12 月 14 日复盘前七天，周期完成 2 场，有效 6 组，两天疲劳均为 2 | 新一周首场 4 → 3 组 | cycle:49/slot:395/v2，完成 3 个有效组 |
| 单独的器械用例，当天器械为空，有同模式同主肌群徒手候选 | 动作 181 → 182，撤销再接受 | cycle:52/slot:417/v4，无器械，完成 1 个有效组 |
| 单独的疲劳用例，可用 30 分钟、疲劳 2 | 4 → 3 组 | cycle:54/slot:433/v2，完成 3 个有效组 |

- TestCycleTwoWeeksMySQL 从 generated 拒绝排期、实际 Adopt 到 12 月 21 日。验证重复读取同 key、拒绝抑制、明显不适、恢复后旧 key 仍失效、双击并发仅一次成功、开始后不能撤销、隔日过期、第二周反馈不足维持。重新读取原计划 JSON 及首场训练与此前相同。
- TestCycleScheduleMySQL 验证同版本并发移至不同日期只成功一次，改期、跳过、休息各自撤销恢复原内容且版本递增。结束后历史可查并可新建。不同身份、ADMIN 和伪造 user_id 不得越权。TestCycleRotationMySQL 验证两份已采纳计划均不自动启用，选中原计划，8 个逆序模板日通过 4 周每周 3 次产生 12 场。
- TestCycleEquipmentMySQL 验证缺器械替代、active 肩部限制阻止推荐和接受、解除后撤销并重新接受。TestCycleEvidence 验证肩部规则、异视角不可比、连续相同事件。TestCycleIncompleteFoodAndPoseMySQL 只记早餐 300–350 千卡不减量，单份低分和降级报告不触发复习，第二份有效同问题报告才提示复习，主动疲劳 2 后才减量。TestCycleBounds 检查组数 1–20、时间 1–45 分钟的组合。
- Chromium 1440×960 使用真实 Vue、回环 Vite、Gin、MySQL，登录上下文及刷新令牌为测试替身。首次读取与首次提交断网后重载，键盘确认排期，切换周与今天，接受、刷新、撤销、刷新、重新接受、启动、刷新和浏览器返回。最终周期 53 安排 425 为 v4，目标 2 组，仍进行中。没有页面脚本错误或横向溢出。另跑阶段 15 首页桌面回归通过。
- 修复了测试夹具遗漏 food_version、桌面断网拦截误伤页面导航、撤销后建议未恢复、前端模板空格和格式、daily 集成测试反向导入 workout 引起的循环依赖。跨包集成测试移到 daily_test，时钟等辅助只在测试构建中导出。

### 命令和环境

修改前在对应目录执行 `go test ./internal/plan/... ./internal/workout ./internal/daily ./internal/profile/... -count=1`，相关包通过，未接隔离库的基线不计集成通过。`uv run python -m pytest -q -k 'plan or rules or risk'` 24 通过。`npm.cmd run test` 18 文件 77 通过。遇到本机 Go 与 uv 缓存的沙箱限制后使用获准的本机环境复跑。

后端 LEFIT_DATABASE_DSN 指向 phase16_blank，迁移后加入合成用户。LEFIT_PHASE10_TEST_DSN、LEFIT_PHASE12_TEST_DSN、LEFIT_PHASE13_TEST_DSN、LEFIT_PHASE15_TEST_DSN 分别指向 lefit_phase10_test、lefit_phase12_test、lefit_phase13_test、lefit_phase15_test。周历复用阶段 13 的隔离夹具，必须装到版本 19。所有库只放测试数据。

| 目录 | 实际命令 | 结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 修复循环导入后退出 0 |
| backend-go | `go test ./... -count=1` | 退出 0。另用 `go test ./... -count=1 -json` 核对顶层 305 通过，13 跳过，含 Redis 10 项及阶段 14、15、16 桌面各一项 |
| backend-go | `go test ./internal/workout -run TestCycle -v -count=1 -timeout 120s` | 单独开启桌面后 8 项均通过，含 Chromium 4.93 秒 |
| backend-go | `go test ./internal/daily ./internal/workout -p 1 -run 'TestCycle\|TestDailyDesktop' -v -count=1 -timeout 120s` | 启用两个桌面开关，阶段 15 首页写入 3 次，周历成功操作 4 次，不含创建周期 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest` | 137 通过、7 跳过，涉及检索与意图评估各 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 19 文件 79 通过，新增 2 项差异展示测试 |
| frontend | `npm.cmd run lint` | 修复后通过 |
| frontend | `npm.cmd run build` | 1705 模块，周历 JS 12.64 kB，主 JS 2195.66 kB、gzip 698.26 kB。保留大包警告 |

浏览器复跑需 Node 可解析 playwright，可设 NODE_PATH 指向外置模块目录。LEFIT_CHROMIUM 指向本机无头 Chromium，本次为 chromium_headless_shell-1248。设置 LEFIT_CYCLE_DESKTOP=1，回归首页另设 LEFIT_DAILY_DESKTOP=1，再运行表中相应用例。脚本自动启动回环服务并创建合成测试记录。

## 变更文件与复用入口

| 目录 | 文件 |
|---|---|
| backend-go/migrations | 000019_cycles.up.sql、000019_cycles.down.sql |
| backend-go/internal/daily | service.go、integration_test.go、export_test.go |
| backend-go/internal/workout | cycle.go、adaptive.go、contra.json、cycle_test.go、router.go、service.go、summary.go |
| ai-service | app/rules/cycle.py、tests/test_cycle.py |
| frontend | scripts/cycle-desktop.cjs |
| frontend/src | api/cycles.ts、types/workout.ts、router/index.ts、layouts/UserLayout.vue、views/user/CycleView.vue、views/user/WorkoutView.vue、components/chat/TrainingPlanCard.vue、components/workout/CycleDiff.vue、components/workout/cycle.test.ts |
| 文档 | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md、docs/phase-16-acceptance.md |

可复用 daily.Snapshot、Calendar、CycleSlot、Proposal、cycleAction、buildMoves、compareReports、前端 cycles.ts 和 CycleDiff。规则投影随 Go 二进制发布，修改 Python 源规则后需要重新导出并构建。没有新增外部服务依赖。

**未验证范围**　未实测真实登录刷新、Redis、PostgreSQL、OSS、外部模型、真人动作与摄像头、阶段 14 独立桌面用例、生产部署、备份恢复或负载。浏览器未逐一覆盖所有建议类型，器械、疲劳和两周复盘由隔离 MySQL 集成用例核对。周历一次读取全部本人事件及活动排程，长历史性能待压测。
