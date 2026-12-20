# LeFit 阶段 15 验收记录 · 每日状态与跨模块数据汇总

2026-12-16，Windows 中文桌面。依据[任务书](ai-prompts/15-daily-state.md)和[阶段 14 验收](phase-14-acceptance.md)，复用阶段 10 的食物事实、档案与器械分类、阶段 13 的训练实例和阶段 14 的报告质量标志。根目录无 Git，以源码 SHA-256 清单核对，保留旧迁移与历史验收。

**结论**　隔离 MySQL 8、Go、前端、离线 Python 和桌面 Chromium 验收通过。规则不依赖模型。此次只交付每日状态和只读建议，不修改训练计划或伤病档案，未执行阶段 16，未操作日常业务库或生产环境。

## 桌面复验

1. 在获准的测试库完成迁移，登录 USER 账号，打开「首页 → 今日概览」。无问卷也能使用首页原有入口。查看建议、依据、缺失项、建议操作、上海汇总时间与四栏记录。展开「统计口径与来源」查看营养区间及版本。
2. 点「填写状态（可跳过）」，可用 Tab、方向键、空格和回车操作。点「跳过本次填写」应无请求写入，已保存的记录不变。再填写睡眠、主观疲劳、明显不适、可用分钟、酸痛部位与器械分类。未填、明确没有和数值零分别保存。时间与器械只属所选日期，同日再次保存替换该日问卷。
3. 「查看当日饮食」进入原打卡页。确认食物后返回首页，在状态表单底部选择「仅记了部分饮食」或「我已记全当天饮食」。只有生活照时不可声明。修改食物后重新核对声明。未声明时即使已有早餐，也只能看到已记录量，不能判断全天摄入是否充足。
4. 保存、刷新、点「修改状态」检查回填。点「前一天」或选择日期更正历史，切换「当日 / 近 7 天 / 前 7 天」。浏览器返回可回到上一日期。历史回顾取当前档案，结合截至该日的事实重新计算，不是历史建议快照。
5. 加载失败点「重试」。提交失败时页面保留输入，可重新点「保存状态」。版本冲突先核对本地输入，再选「放弃本次输入并重新加载」。若服务器已提交但网络丢失响应，重新提交旧版本会冲突，请重读确认。未提交草稿刷新即丢失。跨标签修改后点「刷新概览」读取新结果。

## 迁移与恢复

在 `backend-go` 执行。进程变量 `LEFIT_DATABASE_DSN` 只指向授权的独立 MySQL 8 测试库，连接启用 `parseTime=true&loc=Asia%2FShanghai`。汇总查询使用 MySQL 8.0.14 起的 LATERAL，原项目还使用 CHECK 约束。本轮实测 8.0.36。

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate version
```

- 新增 `000018_daily_state.up.sql` 和对应 down。`daily_states` 按 (user_id,state_date) 唯一，保存 manual 来源、问卷 JSON、可空饮食声明、食物摘要版本、问卷版本、更新时间。`pose_sessions` 增加 (user_id,started_at) 索引。没有修改阶段 01–14 迁移，无 PostgreSQL 或 Redis 迁移。
- 本次临时 MySQL 仅监听 127.0.0.1:34515。phase15_blank 空库 up 至 18。phase15_upgrade 在新增迁移前装至 17，插入合成用户和一场已结束训练，再 up、`go run ./cmd/migrate down 1`、up。17 → 18 → 17 → 18，各次 dirty=false。回退、重升后该场训练仍为 3 个有效组、版本 2。四个专用集成库也均装至 18。中途测试进程中断，继续时核对数据目录并重启了同一隔离实例，最终正常关闭，移除本轮临时实例目录。
- down 1 删除新索引和每日状态表，会丢失问卷与声明。此次只在没有新问卷的测试副本验证降级。已有新数据时先停写、备份全库并在副本验证恢复。若须保留记录，可先回退应用并保留 18 的增量结构，或在独立库恢复升级前快照，保留 18 的副本用于对账和恢复。没有实测生产备份恢复。

## API

沿用 `code`、`error_key`、`message`、`data`、`request_id`。下表使用完整路径。响应设 `Cache-Control: private, no-store`。

| 请求 | 说明 |
|---|---|
| GET /api/v1/daily-state/:date | 从原登录中间件取本人 ID，返回每日状态。无记录返回 200 和缺失状态。ADMIN 也只能读自己 |
| PUT /api/v1/daily-state/:date | 整日替换，省略可选答案即清空。锁用户行并校验版本，成功后读取最新完整结果。拒绝未知字段、超 8 KiB 和额外 JSON |
| GET /internal/v1/users/:id/daily-state?date=2026-12-01 | 沿用内部端口密钥、来源和限流。日期缺省为上海今天。返回日期、时间、事实版本、建议、热量对比、三段精简统计。无问卷原值、档案详情、器械编号、食物名称、照片、日记、聊天、训练反馈原文或姿态坐标 |

日期为 YYYY-MM-DD，支持 1000-01-14 至上海今天，最早日期为 MySQL 日期范围预留前 13 天。公开接口不接受指定用户的请求体。错误沿用参数非法 400、无权 403、资源不存在 404 等约定，新增 [2049 DAILY_STATE_CONFLICT](error-codes.md) 对应 409。公开路由仍先验证登录。

首次提交示例，日期 `2026-12-01`。器械空数组代表当天无器械可用。

```json
{
  "version": 0,
  "sleep_hours": 7.5,
  "fatigue": 2,
  "soreness": ["肩"],
  "discomfort": false,
  "available_minutes": 25,
  "equipment_category_ids": [],
  "diet_complete": null
}
```

- sleep_hours 为 0–24 小时，步长 0.5。fatigue 为整数，0 不疲劳、1 轻微且不影响训练、2 明显且想减少训练、3 很疲劳且想休息。discomfort 为布尔值。available_minutes 为 0–600 整数。各项 null 表示未填。
- soreness 可选肩、手臂、胸、背、腰、髋、大腿、膝、小腿、足踝、其他。equipment_category_ids 为档案所用的器械或场地分类 ID，最多 50 项，仅接受含已发布器械的分类。两个数组均不得重复，[] 表示明确没有，null 表示未知。
- diet_complete 的 true、false、null 分别表示本人声明记全、只记部分、未知。声明前须有食物记录。从 GET 的 survey 取 version 和 food_version，修改时提交原版本与全部要保留的答案，声明非空时必须回传对应 food_version。初始问卷版本为 0。食物摘要包含当日食物打卡 ID、日期、区间和更新时间。版本不符时旧声明按未知处理，携过期食物版本声明会返回 409。
- 响应中的 survey 另有 source 和 updated_at，首次未填时分别为空字符串与 null。profile 返回当前 injury_status、active_conditions 数量、session_duration_min、equipment_category_ids 与截至所选日是否已有采纳计划 has_adopted_plan。facts_version 是日期、档案基准、14 天事实与规则版本的 SHA-256，读取时间 as_of 不参与摘要。没有派生状态缓存。

公开响应 data 节选，示例为已确认风险状态、主动反馈疲劳且时间缩短的测试情形。省略其他字段及后续解释。

```json
{
  "date": "2026-12-01",
  "as_of": "2026-12-01T00:01:00+08:00",
  "day": {
    "nutrition": {"source":"food_checkins","available":true,"days":1,"entries":1,"kcal_min":300,"kcal_max":350,"complete_days":0,"partial_days":0},
    "training": {"available":false,"sessions":0,"completion_pct":null,"avg_rpe":null},
    "pose": {"reports":1,"usable":0,"degraded":1,"available":false,"issues":{}}
  },
  "decision": {
    "rule_version":"daily-v1",
    "state":"adjust",
    "allowed_actions":["review","review_options"],
    "reasons":["你反馈疲劳已影响训练意愿，请重新考虑本次安排。"],
    "missing":["近 7 天结束训练","有效组用力反馈","连续 7 天记全并有热量的饮食","完整有分姿态报告"]
  },
  "trend":"insufficient"
}
```

### 事实与优先级

- day 为 D，recent 为 D−6 至 D，previous 为 D−13 至 D−7，均含首尾。每段返回 from、to，四类事实各有 source、available、days、updated_at。时间取窗口内仍存在的贡献记录，删除后可能回退或为空。用 as_of 看本次读取时间。只在同一 MySQL 可重复读快照中汇总。
- nutrition 仅计 food 明细所在打卡，按 checkin_date。entries 是打卡条数。热量按已确认明细成对累加，protein_g、carbs_g、fat_g 沿用阶段 10 的成对总量，缺任一条对应营养素则该项合计为 null。完整性按声明计天数，与营养字段齐全程度分开。仅两周均有 7 天记全且热量可用时对比记录区间，分离返回 higher 或 lower，重叠为 overlap，其他为 insufficient。没有按未记日期补零。
- training 按上海开始日取 finished 实例，读取当前 planned_sets、effective_sets。每个动作以其原目标组数为上限累计非热身完成组 matched_sets，完成率为达成组数除以目标组数的百分比，保留一位小数。自由动作、追加组不能抵消其他动作缺口。没有目标或没有已结束训练时比率为 null。没有排期证据时不将模板日映射为星期。rpe_count 和 avg_rpe 只取填写了 RPE 的有效组。
- pose 按会话上海开始日取本人报告。reports 为总数，usable 仅包括正常结束且会话与报告完整、有质量分的样本。issues 按事件码计次。过期或降级仅计入降级数量，完整无分也不可用。不从不同动作的混合报告推断退步。姿态导入只通过已结束训练计入有效组。
- survey 按实填天数汇总 sleep_days、avg_sleep_hours、fatigue_days、avg_fatigue、discomfort_answered_days 和 discomfort_days。单独声明饮食不计问卷天数。当前问卷只约束当天，不改档案或计划。
- 旧档案快照键 `lefit:cache:profile:ai-context:v1:<uid>` 仍使用原 TTL。沿用食物创建、更正、删除和训练结束、更正的失效回调，新增问卷提交、姿态完成及过期失效。每日接口直接查源表，移日、历史更正或删除后，受影响日期与两段周窗口在下次读取时一起重算。手帐排版和日记正文不属于训练或饮食事实。

规则集中在 `internal/daily/rules.go`，版本 daily-v1。先检查暂停，再处理风险未知与调整依据。每种状态都可 review 查看记录，其余动作如下。

| 优先顺序 | 状态与操作 | 判定 |
|---|---|---|
| 1 | pause 暂停并进一步确认，confirm_limits | 本人报告明显不适、当前档案标记有伤病或存在 active 限制 |
| 2 | insufficient 信息不足，complete_info | 伤病状态或明显不适尚未确认 |
| 3 | adjust 建议调整，review_options | 主动选择疲劳 2–3、局部酸痛、时间为零或少于档案单次时长、明确缺少常用器械分类 |
| 4 | insufficient 信息不足，complete_info | 其余必需答案、已采纳计划或近期已结束训练缺失，或睡眠填 0 需核对 |
| 5 | as_planned 按原计划，follow_original | 问卷与风险已确认，有计划和近期训练，未触发以上规则 |

这些操作范围用于解释建议，不执行计划变更。饮食、用力和姿态不足在缺失项中列明，不直接判定身体状态。疲劳分级、任何局部酸痛均提示核对、用档案时长与分类作为基准、要求近期训练和整周完整记录均为开发假设。尚需专业人员评估量表、风险分层和适用人群。没有准备度分数、医疗诊断或自动增负。

## 测试与证据

修改前在相应目录执行 `go test ./internal/workout ./internal/profile/... ./internal/checkin/... ./internal/pose/... -count=1` 通过，未配置独立库的基线不算集成通过。`uv run python -m pytest -q -k "rules or risk"` 13 通过，`npm.cmd run test` 17 文件 74 通过。

最终 Go 检查将 LEFIT_DATABASE_DSN 指向 phase15_blank，迁移后补入合成测试用户。LEFIT_PHASE10_TEST_DSN、LEFIT_PHASE12_TEST_DSN、LEFIT_PHASE13_TEST_DSN 和 LEFIT_PHASE15_TEST_DSN 分别指向 lefit_phase10_test、lefit_phase12_test、lefit_phase13_test、lefit_phase15_test。Go 与 uv 的默认缓存遇到沙箱访问限制后，使用获准的本机工具链复跑。

| 目录 | 实际命令 | 本轮结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 全量通过，另用 `go test ./... -count=1 -json` 核对顶层 298 通过、12 跳过。10 项依赖 Redis，另两项为阶段 14、15 的独立桌面测试 |
| backend-go | `go test ./internal/daily ./internal/pose/service -count=1` | 通过，含真实隔离 MySQL 的逐组更正、历史食物编辑和姿态缓存回调。新增两周与并发用例后又跑全量 |
| backend-go | `go test ./internal/daily -run TestDailyDesktop -count=1 -v -timeout 150s` | 单独启用通过，最终复跑约 4.2 秒，3 次成功写入 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest` | 136 通过、7 跳过，涉及知识与意图评估各 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 18 文件 77 通过，含新增 3 项 |
| frontend | `npm.cmd run lint` | 修复模板排版和全角空格后通过 |
| frontend | `npm.cmd run build` | 构建 1698 模块，主 JS 2195.26 kB，gzip 698.13 kB，Vite 保留大于 500 kB 警告 |

### 固定数据和权限

- TestDailyMySQL 使用两个独立身份，时钟为 2026-11-30 16:01 UTC，默认日期为上海 12 月 1 日。空库用户信息不足，热量和完成率为 null。合成 non_food 生活照明细不记热量。仅早餐 300–350 千卡，完整性未知。本人声明后记全 1 天。初次测试给 non_food 夹具带入热量被旧约束拒绝，已改为 NULL 并复跑。
- 目标 2 组，3 个有效组及 1 个热身组，达成封顶 100%，平均 RPE 为 7。降级姿态事件未计入问题，完整有分夹具计膝内扣 1 次。正常完整问卷返回按原计划。疲劳 3、15 分钟低于档案 45 分钟、器械从常用分类变为空分别触发建议调整。明显不适和 active 限制各自触发暂停，问卷不改档案伤病状态。经阶段 13 Change 更正用力 6 的组为跳过，当日有效组变 2，周平均 RPE 为 7.5。
- 测试身份缺失、ADMIN 读取本人空状态、伪造 user_id、未来日期、非法小数、未发布分类、旧问卷版本、旧饮食版本、内部密钥缺失和正常内部读取。精简摘要不返回原始问卷与档案字段。TestConcurrentDailyMySQL 同版本并发首次提交两次，成功一次、冲突一次、回调一次。
- TestSlidingMySQL 只改 11 月 25 日一条记录。通过阶段 10 SaveEntry 把热量上限从 350 改到 420，当日和 12 月 1 日近七天同时更新，蛋白质 0–4.5 克，脂肪未知。旧记全声明失效，另一用户事实版本不变。经原仓储 Edit 事务移至 11 月 24 日，转入前七天，随后经 Delete 删除，前七天热量恢复未知。移日使用固定日期仓储夹具，未绕改公开接口的 30 天限制。
- TestComparableWeeksMySQL 逐日建立 14 天合成记录与声明，近周下限 4200、前周上限 2450，返回 higher。前周首日新增一条食物，前周记全天数降至 6 天，趋势停止比较，近周不变。另验证主动改为部分。TestDecisions 表驱动 12 种场景断言四种状态及完整允许动作集合。TestComparableCoverage 验证区间方向、重叠、缺天、零与非法值。
- 阶段 14 TestRealSessionEventsAndFinish 增加首次完成与重复结束的缓存失效次数断言。Python 使用 httpx.MockTransport 核对日期、内部密钥、请求 ID、空完成率、拒绝访问和畸形响应。未调用真实模型。

### 桌面浏览器及复跑

- frontend 已安装项目依赖，Node 能解析 playwright，外置模块可设置 NODE_PATH。配置上述阶段 15 专用测试库，设置 `$env:LEFIT_DAILY_DESKTOP='1'`，LEFIT_CHROMIUM 指向本机 Chromium 无头可执行文件，本次为 chromium_headless_shell-1248。执行表中 TestDailyDesktop 命令。测试自行启动回环 Vite、Gin，新增合成用户、早餐及公开测试器械分类，勿指向日常库。
- Chromium 1440×960，真实 Vue、Go 每日接口、器械分类、训练摘要和 MySQL。用户上下文与令牌刷新为替身。首次读取断网后重试，跳过不写入，回车展开，选择肩部、分类、记全及明显不适，模拟首次提交断网后输入保留。重试出现暂停，刷新回填，再修改不适，风险仍未确认时显示信息不足。前一天补填 6.5 小时，刷新和浏览器返回恢复当天 7.5 小时，近周实填平均 7 小时，前周未填。无页面脚本错误或横向溢出。
- 首轮发现格式化后多语句模板事件无法通过 Vite 解析，改为独立函数。浏览器定位器曾同时命中不适说明和酸痛标签，已限定标签并复跑。前端单测另覆盖未填与 0、显式空数组、分类失败重试、部分摄入和降级报告展示。

## 变更清单与交接

路径相对根目录，排除构建物和工具缓存。

| 位置 | 文件 |
|---|---|
| backend-go/migrations | 000018_daily_state.up.sql、000018_daily_state.down.sql |
| backend-go | cmd/api/main.go |
| backend-go/internal/daily | model.go、service.go、facts.go、rules.go、router.go、rules_test.go、integration_test.go |
| backend-go/internal/pose/service | service.go、events.go、worker.go、ruleconfig_integration_test.go |
| ai-service | app/clients/go_internal.py、tests/test_go_internal.py |
| frontend | scripts/daily-desktop.cjs |
| frontend/src | api/daily.ts、types/daily.ts、pose/labels.ts、views/user/HomeView.vue、views/user/PoseReportView.vue |
| frontend/src/components/daily | DailyCard.vue、DailyForm.vue、FactsPanel.vue、daily.test.ts |
| 文档 | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md、docs/phase-15-acceptance.md |

后续可复用 `daily.Service.Read`、`decide`、`facts_version`、`decision.allowed_actions`、`GoInternalClient.get_daily_state` 和首页三个组件。姿态问题中文标签已从原报告页抽出共用。没有新增写计划接口。

**未验证范围**　没有实测真实登录与刷新令牌、跨进程 Redis 缓存及故障、PostgreSQL、OSS、外部模型、Python 与实际内部端口的网络联调、真人训练或专业量表校验、生产部署与负载。未重跑阶段 14 摄像头桌面用例。本轮浏览器仅验证阶段 15 首页，接口身份和样本来自隔离夹具。真实环境可使用授权测试账号按上文步骤复验，另用专用 Redis 测试资源复跑缓存相关用例。
