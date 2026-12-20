# LeFit 阶段 13 验收记录 · 今日训练与逐组记录

2026-12-16，Windows 中文桌面。依据[阶段 13 任务书](ai-prompts/13-workout.md)、[阶段 12 验收](phase-12-acceptance.md)、[阶段 11 手帐](phase-11-acceptance.md)和本地源码实施。根目录无 Git，使用修改前后 SHA-256 文件清单核对。只执行本阶段。未改生产环境、日常业务库和旧迁移。

**结论**　隔离 MySQL 8、Gin、Vue 构建产物和 Chromium 主流程通过。旧计划目标 4 组，完成 3 组，跳过 1 组。重复结束后仍为 1 次训练，计划、实际和 AI 汇总分开显示。手帐正文和版本保持不变。真实登录与令牌刷新、Redis 和外部模型不在本次通过范围内。

## 桌面操作与复验

1. 使用测试用户登录，在「AI 助手」生成并采纳计划，点卡片的「今日训练」。也可从首页或顶栏进入「今日训练」，默认取最近采纳的一份。没有计划时可以直接点「无计划开始」。有未结束的训练时先点「返回训练」。
2. 选择周期周和训练日，核对目标，点「按计划开始」。标准动作可展开「动作教学」。器械被占用时，在该动作还没有完成组或跳过组时点「替换动作」，选择当前可用器械或留空查询徒手候选，填写原因再选动作。无匹配的旧名仍可直接记录。
3. 输入实际次数或时长，可填外部重量、RPE，勾选徒手或热身。Tab 切换输入，回车或「完成」保存并开始休息。「跳过」清除这组的实际值。「增加一组」和「减组」只影响本次。「添加本次动作」可选标准动作及器械，也可输入自定义名称。展开「上次实际」查看以前的同动作记录。
4. 点「暂停」，刷新或从首页返回，检查已保存组与剩余休息时间。点「继续」恢复。断网时保持页面，恢复后点「重试提交」。另一标签页已修改时先核对待保存的输入，再点「重新加载」。服务器只恢复已提交的数据。放弃需二次确认，放弃后不能继续。
5. 填写可选反馈后点「结束训练」。至少需要一个完成组。核对目标、完成、跳过、有效组、耗时和容量。需要更正时点对应组「更正 → 保存更正」。回到「今日训练」或「训练档案」看周趋势，首页、档案和「饮食打卡与手帐」所选日期的摘要均可回到详情。手帐不需要为训练摘要另点保存。

## 统计与状态约定

- 计划 1.0 的 `cycle_weeks` 为周期长度 1–52 周，本次 `cycle_week` 由用户在范围内选择。`day_index` 是模板中实际存在的日编号 1–14，不能当作星期或数组下标。原 `sets` 为每动作目标组数 1–20，`reps` 为文字，如“8–12”，`duration_seconds` 为目标秒数，两者可以并存。`rpe` 为目标用力程度 1–10，`rest_seconds` 为组间休息 0–600 秒。模板组数不乘周期周数。本次计划总组数只取所选日原目标。追加动作不增加目标。
- 训练从 active 开始，可与 paused 互转。两种状态均可结束为 finished 或放弃为 abandoned。仅 active 可编辑过程。finished 仅允许组更正，不能清除最后一个完成组。结束重放只读当前结果。暂停冻结耗时与休息，继续时顺延截止时间。耗时为起止差扣暂停，包含正常组间休息。统计按开始时的上海自然日，跨午夜不拆分。
- 只统计 finished 的最新结果。完成组含热身，有效组为完成组扣热身。跳过和未提交组均不计完成，二者分开显示。徒手与计时组可计有效组。容量为具有明确外部重量和次数、未标记徒手且未填时长的有效组的 kg × 次数之和。无可比较组返回 null，页面显示横线。显式 0 kg 可以得到 0。混合训练只累计可比部分，建议结合同一动作、器械和组别比较。
- 近 28 天包括今天和前 27 个上海自然日，周趋势按连续 7 天一段，共四段。动作历史按实际标准 ID 匹配，无 ID 只匹配同名无 ID 记录。独立姿态会话、采纳次数、未结束或放弃的训练均不能填充实际完成值。

## 迁移与恢复

在 `backend-go` 目录，将进程变量 `LEFIT_DATABASE_DSN` 指向获准的独立 MySQL 8 库，连接启用 `parseTime=true&loc=Asia%2FShanghai`。不在文档或日志中记录凭据。

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate version
```

- 新增 `000016_workout.up.sql` 与对应 down。workouts 保存用户、开始键、计划关联、状态、时间、结果与版本。workout_moves 保存原目标 JSON 和实际动作快照，workout_sets 单独保存实际字段，workout_revisions 保存每个完成及更正版本。组级 pose_session_id 仅预留，未开放写入、姿态联动或页面入口。无需 PostgreSQL 或 Redis 结构迁移。
- 本轮临时 MySQL 8.0.36 仅监听回环端口 34413。phase13_blank 从空库直接安装到 16。workout_upgrade 从 15 插入带旧动作名、无 exercise_id 的采纳计划，执行 up、`go run ./cmd/migrate down 1`、up，得到 16 → 15 → 16，均 dirty=false。旧 plan_json 的 MD5 始终为 `39f5da57cf2cd6086d4b8efb0abc8ae8`。三个集成库也已迁到 16。浏览器夹具及临时 MySQL 验收后均已正常关闭。
- 开发中最初的存储生成列与 MySQL 外键级联冲突，首次建表失败。确认四个临时库没有任何 workout 表后，仅修正这些临时库的失败迁移标记，改用虚拟生成列并复验。最终空库验证使用另建的新库。已有应用库不可照搬失败标记修复。
- 回退前停止写入，备份全库，在独立副本验证恢复。down 1 会删除四张训练表及更正历史，仅在确认可舍弃训练数据的副本使用。需要保留实际记录时保留版本 16 数据及完整快照，回退应用前先在副本验证兼容性，必要时用升级前快照恢复到另一库并保留新版训练数据待回迁。未对业务库试回退。

## API

公开路径统一带 `/api/v1`。沿用登录上下文、code、error_key、message、data 和 request_id。用户 ID 不从请求体取，管理员同样受本人归属校验。请求体拒绝未知字段和多余 JSON。下表和示例省略响应外壳。

| 方法与相对路径 | 内容 |
|---|---|
| GET /workouts | current 为进行中或暂停的本人实例摘要，latest_plan_id 为最近采纳计划，items 为最近 20 次完成结果，weeks 为四段趋势 |
| GET /workouts?date=2026-12-16 | items 为上海开始日等于所选日期的全部完成结果，手帐只读 |
| POST /workouts | key 为客户端生成的 36 字符 UUID。计划训练附 plan_id、cycle_week、day_index。自由训练只传 key。返回实例详情 |
| GET /workouts/:id | 本人详情，含 moves、target、sets、version、started_at、paused_at、paused_ms、rest_until、ended_at 和反馈 |
| POST /workouts/:id/actions | 传最新 version、action 与对应参数，成功返回更新后的详情。路径 id、move_id、set_id 分别为训练、动作实例和组编号 |
| GET /workouts/moves/:id/history | 按本人的动作实例查此前最多 10 项同类动作，含训练日期、workout_id、器械和已完成组 |
| GET /exercises、POST /exercises/:id/alternatives | 复用阶段 12 已发布目录和候选。这里的 id 为标准动作编号。写入时再次核对发布状态、替代关系及器械关联 |

示例中的 ID 需要替换为上一步响应中的值。开始与逐组写入各自使用独立的请求体。

```json
{"key":"f26eade4-42ea-40d8-8cb9-a77d4a78f241","plan_id":13,"cycle_week":1,"day_index":2}
```

```json
{"action":"save","version":1,"move_id":31,"set_id":71,"actual":{"status":"completed","weight_kg":12.5,"reps":10,"duration_seconds":null,"rpe":7.5,"warmup":false,"bodyweight":false}}
```

| action | 字段及限制 |
|---|---|
| save、correct | move_id、set_id、actual。completed 要求 reps 1–10000 次或 duration_seconds 1–86400 秒，均为整数。weight_kg 可空或 0–2000，rpe 可空或 1–10，至多两位小数。徒手不能同时填重量。跳过传 `{"status":"skipped"}`。correct 只用于完成后 |
| add_move | name 为手动动作名，最多 100 字，或传标准 exercise_id 和可选 equipment_id。非徒手动作必须有已关联的公开器械。rest_seconds 0–600。每场最多 30 个动作 |
| replace | move_id、exercise_id、可选 equipment_id、reason 1–200 字。要求原标准动作可匹配且所有组均待记录。保留原名称、器械、目标，临时添加动作替换时原目标组数为 0 |
| add_set、remove_set | move_id，减组另传 set_id。每动作保留 1–50 组。只能移除待记录组 |
| pause、resume、abandon | 只需 action、version |
| finish | 可选 feedback 最多 500 字。例 `{"action":"finish","version":7,"feedback":"本次记录已核对"}` |

- 同一用户仅能有一个 active 或 paused 实例。唯一开始键防止重放。开始和编辑均串行校验，编辑锁定本人实例。相同版本和内容的最近一次成功操作重试直接返回当前记录。不同内容使用过期版本返回 409。组按稳定 ID 更新。结束和更正在同一事务内固化结果与版本，提交后失效档案缓存。手帐不写入训练数据。
- 参数非法 400 AUTH_INVALID_INPUT，越权计划 404 TRAINING_PLAN_NOT_FOUND，越权训练、组或历史 404 SYSTEM_NOT_FOUND，已有进行中训练、版本或状态冲突 409 WORKOUT_CONFLICT（2048）。见[错误码](error-codes.md)。
- 内部 GET `/internal/v1/users/:id/training-summary`、`/internal/v1/users/:id/ai-context` 复用内部鉴权，浏览器不直连。前者保留 adopted_plans，实际部分按已结束实例统计。后者在档案缓存读取后装配最新 training_stats。无记录时 available=false、reason=NO_TRAINING_RECORDS、次数及组数为 null。实际示例节选如下。

```json
{"window_days":28,"actual_training":{"available":true,"reason":"","sessions":1,"planned_sets":4,"total_sets":3,"effective_sets":3,"skipped_sets":1,"elapsed_seconds":1,"volume_kg":125}}
```

```json
{"training_stats":{"available":true,"recent_4w_sessions":1,"recent_4w_sets":3}}
```

## 测试结果与证据

基线在修改前执行。backend-go 运行 `go test ./internal/plan/... ./internal/profile/service ./internal/equipment/service -count=1` 通过。ai-service 运行 `uv run python -m pytest -q -k 'plan or professional_pipeline'`，25 通过。frontend 运行 `npm.cmd run test`，15 文件、62 通过。

Go 全量运行时设置 `LEFIT_DATABASE_DSN`、`LEFIT_PHASE13_TEST_DSN` 指向 lefit_phase13_test，另设 `LEFIT_PHASE10_TEST_DSN`、`LEFIT_PHASE12_TEST_DSN` 分别指向 lefit_phase10_test 和 lefit_phase12_test。均为本次独立实例的合成数据。未接入 Redis。沙箱对 uv 和 Go 默认缓存访问失败后，使用授权的本机项目环境复跑。

| 目录 | 实际命令 | 本次结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 退出 0，30 个测试包 ok。另用 `go test ./... -count=1 -json` 核对，289 个顶层测试通过，10 个 Redis 相关测试跳过，涉及缓存、档案、器械与限流 |
| backend-go | `go test ./internal/workout -count=1 -v` | 4 项通过，其中 3 项连接 MySQL，另 1 项为离线校验及容量测试 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest` | 131 通过，7 跳过。知识评估 1、意图评估 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 16 文件、66 项通过，新增 4 项 |
| frontend | `npm.cmd run lint` | 退出 0，无警告 |
| frontend | `npm.cmd run build` | 1684 模块，训练页异步 JS 18.84 kB，gzip 7.43 kB。主 JS 2169.48 kB，gzip 687.53 kB，Vite 仍提示超过 500 kB |

| 必验场景 | 观察与断言 |
|---|---|
| 采纳前后与旧计划 | Chromium 联调先用 API 对 generated 计划开始，返回 400。通过原采纳 API 采纳后，今日训练默认该计划。两条内部读接口在首次结束前均不可用。模板第 2 天只有无 ID 的旧版动作，4 组，目标 8–12 次，正常启动、结束 |
| 完成、跳过与重复 | TestWorkoutMySQL 对同一开始、保存和结束分别重放。1 次、3 完成、1 跳过、目标 4。页面首组 12.5 kg × 10，第二组徒手 8 次，第三组 30 秒，末组跳过，容量 125 kg。浏览器核对详情、列表、training-summary 和 ai-context。模板另有 1 组的第 5 天，没有混入本次目标 |
| 重试、双标签和权限 | 首次保存已到达 Go 并提交，Playwright 将其响应替换为 502。点「重试提交」仍为同一组。第二标签旧版本暂停触发冲突，点「重新加载」看到已保存组。TestSwapAndFreeMySQL 两个 goroutine 同版本写不同次数，仅一次成功。另一用户带 ADMIN 角色读写训练、读动作历史或使用原用户计划均为 404。请求体伪造 user_id 返回 400 |
| 计时和跨日 | 浏览器暂停后刷新再继续。Go 注入上海时间 23:59:30 开始，10 秒后暂停 60 秒，恢复时剩余休息 50 秒，60 秒后结束，净耗时 70 秒，仍归开始日。超过 28 天后实际统计为空。Vue 离线测试验证跨日暂停倒计时 |
| 更正和事务 | 浏览器更改首组 10 → 12 次，训练 20 的 v8、v9 快照分别为 125、150 kg。Go 另验改跳过后完成组 3 → 2，容量 null，档案、日页和周趋势同步。TestFreeSwapAndRollbackMySQL 尝试将最后一个完成组更正为跳过，返回 400，重新读取版本及组均未改变 |
| 自由训练、教学和替代 | 自定义同名动作显示上次记录。增组、减组、计时组、结束和另起一场确认放弃均实测。模板第 5 天展开教学、用标准徒手候选替换并结束。补测自由训练替换保留原名且目标 0。热身只计完成，计时、徒手、缺重和热身不产生负重容量。两份原计划 JSON 的校验值保持不变 |
| 手帐和入口 | 所选日页展示 4/3/1 的目标、完成与跳过。浏览器核对手帐正文，查库更正后仍为原正文且 version=3。日页、首页、训练档案点回同一训练，浏览器后退返回日页。训练模块没有 journal 写路径 |
| Python 取数 | 临时脚本通过项目 GoInternalClient 和 ToolExecutor 的真实回环 HTTP 请求读取合成用户数据。两次计划训练加一次自由训练共 3 次、5 个完成组、150 kg，额外放弃的一次不计。训练计划消息中有真实组数，无反馈正文。test_workout_summary.py 覆盖有数据和无数据的消息组装，不调用模型 |

### 浏览器与替身边界

Playwright 驱动 1440 × 960 无头 Chromium，加载 Vite 构建产物。临时 `go test -overlay` 夹具仅监听回环地址，加载本项目真实训练、计划、目录、档案、手帐、饮食路由与隔离 MySQL，内部读路由使用测试密钥。认证上下文、刷新响应和空姿态报告列表是测试替身。未使用摄像头、模型、个人素材或公开教学种子。通过键盘启动、组输入、刷新、浏览器返回、错误恢复和页面跳转，并查看了训练页截图。两轮浏览器用例均通过。临时脚本未放入产品代码。

本轮修复了迁移外键冲突、初版越权测试没有真实第二用户、模板多行点击表达式导致 Vite 编译失败、lint 空白和组件解析警告。另检查了写事务对连接池的使用，避免开启事务后再占用另一连接查询目录或计划。训练 SQL 日志过滤绑定参数。

## 变更清单与复用入口

以下路径相对于项目根目录，不计构建物、解释器缓存和临时夹具。

| 目录 | 新增或修改 |
|---|---|
| backend-go/migrations | 000016_workout.up.sql、000016_workout.down.sql |
| backend-go/cmd/api | main.go |
| backend-go/internal/workout | model.go、router.go、service.go、summary.go、workout_test.go |
| backend-go/internal/plan | dto/dto.go、repository/repository.go、service/service.go、service/service_test.go |
| backend-go/internal/profile/service | ai_context.go、service.go |
| ai-service | app/agents/common.py、tests/test_workout_summary.py |
| frontend/src | api/workout.ts、types/workout.ts、router/index.ts、layouts/UserLayout.vue、components/chat/TrainingPlanCard.vue |
| frontend/src/components/workout | AddMove.vue、MovePanel.vue、SetRow.vue、WorkoutSummary.vue、format.ts、workout.test.ts |
| frontend/src/views/user | WorkoutView.vue、HomeView.vue、ProfileView.vue、CheckinView.vue |
| 文档 | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md、docs/phase-13-acceptance.md |

- **隔离样本**　创建获准的独立空库 lefit_phase13_test，迁移到 16，令 LEFIT_PHASE13_TEST_DSN 与该库 DSN 一致。在 backend-go 中运行 `go test ./internal/workout -count=1 -v`。未配置该变量会跳过 3 项数据库测试。workout_test.go 的 sample(t) 每次生成两个独立用户、两项同模式教学样本、含无 ID 和标准动作的已采纳计划及测试路由。TestWorkoutMySQL 补入手帐，TestSwapAndFreeMySQL 生成自由训练和替换场景。测试会追加记录，仅在独立测试库运行。
- **后续复用**　可复用 workout.Service 的 Get、Overview、History、ActualTraining、TrainingStats，组的稳定 ID，前端 WorkoutSummary 和 MovePanel。保留 pose_session_id 空位，未开发下一阶段。
- **未验证与限制**　未实测真实账号和刷新令牌、Redis 故障及跨进程缓存、外部模型、OSS、真实摄像头、生产部署和大并发。可在获准测试环境按开头路径复验，另配置独立 Redis 后重跑 Go 缓存相关测试。真实模型需单独核验无数据时的回答。当前不提供离线队列或跨标签实时推送，未提交的组输入和反馈刷新会丢失。训练列表展示最近 20 次，可通过日期查看更早记录。旧计划无唯一目录匹配时只保留原名，无法自动判断替代关系。
