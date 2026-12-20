# LeFit 阶段 14 验收记录 · 本地实时姿态教练与训练报告关联

2026-12-16，Windows 中文桌面。依据[阶段 14 任务书](ai-prompts/14-pose.md)和[阶段 13 验收](phase-13-acceptance.md)执行。复用[阶段 07 姿态接口](phase-07-api.md)、[阶段 12 标准动作映射](phase-12-acceptance.md)、阶段 13 的训练实例与逐组事务。根目录无 Git，按前后 SHA-256 清单核对。未改旧迁移、日常业务库或生产环境，未执行下一阶段。

**验收结论**　隔离 MySQL、Go API、前端自动化、离线 Python 和 Chromium 桌面流程通过。三动作计数和计时使用合成关键点。真实本地模型在虚拟相机上验证了加载、推理、失败恢复及释放。没有获准的真人动作样本，准确率、真实语音效果及外部模型表现待测。

## 桌面复验

1. 只在获准的测试库升级到 17。使用既有测试账号登录。关联入口需要阶段 12 目录中已发布且带 `squat`、`pushup` 或 `plank` 姿态码的标准动作。若仅有种子草稿，先按阶段 12 流程核实再发布。此次没有替用户发布目录。手填同名动作不会自动关联。
2. 「今日训练 → 按计划开始」或「无计划开始 → 添加本次动作 → 选择标准动作 → 添加动作」。先保存手填组，再点对应动作的「姿态教练」。核对锁定的动作、机位图、视角及规则版本。平板目标时长为整场 10–600 秒，默认 60 秒。
3. 点「开始…训练 → 开启相机」，确认浏览器授权。检查头脚及两侧关节入镜。就位后观察膝角、肘角或肩髋踝角、中文阶段、有效次数或有效秒数和当前一条纠错。可静音。侧面俯卧撑不判断肘外展。遮挡后重新就位，确认没有跨段拼接动作。暂停、切后台后需手动恢复。用 Tab 与回车操作。
4. 用「完成本组」分组并重新就位，最后一组可直接点「结束训练并生成报告」。网络故障时保持页面，恢复后重试结束。报告展示分组、问题分布、组次时间线和可比趋势。次数动作以未命中高级别问题的计数为有效次数，半程另计幅度。平板只计稳定区间，预填时向下取整秒。
5. 在「导入今日训练」逐组核对。默认建议填入同序号的空组，已填或已跳过的组默认保留，可选合并至指定组或追加。选定后能修改建议值。合并只替换本次指标并标记完成，保留其余字段，包括原重量、热身、徒手、RPE。没有测量重量。已导入来源不可再选，随后可从训练组手动更正。
6. 点「确认导入 → 返回本次动作」，页面定位到原动作。点组旁「姿态报告」可回看。结束今日训练后核对训练档案和当日手帐摘要。训练次数仅来自已结束的 workout。顶栏「姿态教练」可独立练习和查看最近报告，无需训练实例，也不会自动写训练组。

## 迁移与恢复

在 `backend-go` 目录，将进程变量 `LEFIT_DATABASE_DSN` 设置为获准的独立 MySQL 8 库，启用 `parseTime=true&loc=Asia%2FShanghai`。

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate version
```

- 新增 `000017_pose_workout.up.sql` 和对应 down。pose_sessions 增加可空 workout_id、move_id 和联合索引。workout_sets 复用 pose_session_id，增加可空 pose_set_index 与唯一键 `uq_pose_import(pose_session_id,pose_set_index)`。用户、动作、状态和实际值在 Go 校验。无需 PostgreSQL、Redis 或规则版本迁移。
- 本次临时 MySQL 8.0.36 只监听回环 34414。phase14_blank 空库直接 up 到 17。phase14_upgrade 先装 16 并写入旧用户、训练、动作和手填 8 次的完成组，再 up、`go run ./cmd/migrate down 1`、up，得到 17 → 16 → 17，均 dirty=false。回退及再次升级后仍有同一条 8 次完成组，来源为空。lefit_phase10_test、lefit_phase12_test、lefit_phase13_test 也已在临时实例装到 17。
- 回退前停写和备份，先在副本校验可恢复。down 1 删除来源组号、会话的训练与动作编号和唯一约束，保留实际组数据及旧 pose_session_id。已有导入后直接降级再升会丢失完整来源和去重依据。需留存关联时保留 17 全库快照，用升级前快照在另一库恢复旧应用，对账后再决定切换。此次只在无新关联的隔离副本实测回退。

## API

沿用 `/api/v1`、现有登录上下文、响应封装、错误码与 request_id。下表省略前缀，示例省略响应外壳。编号均为示例，复验时使用本人真实响应的编号。

| 请求 | 约定 |
|---|---|
| POST /pose/sessions | 原 action_type、view_angle、可选 planned_duration_ms 保留。workout_id 与 move_id 同传或同省略，后者是动作实例编号。关联创建锁定并校验本人 active 训练、动作归属和已发布目录姿态码，固化当时 rule_version |
| GET /pose/sessions/:id | data.session 增加可选 workout_id、move_id、report_id，以及 last_seq，尚未上传为 0。已结束的会话入口直接回到原报告 |
| POST /pose/sessions/:id/events | seq 从 1 开始且跨组递增，set_index 从 0 开始，rep_index 每组从 1 开始。5 秒或组结束同步。同 seq 同摘要返回 duplicate=true，异内容冲突。问题码、级别和不支持的视角按历史版本校验 |
| POST /pose/sessions/:id/finish | 兼容原空请求。可附 `?incomplete=1` 声明中断。先事务提交统计，完整报告可选点评总预算 10 秒。重复结束返回原报告 |
| GET /pose/reports/:id | data.report 除原统计外增加 valid_reps、sets[].valid_reps，可选 workout_id、move_id、gap_reason、rep_events、issue_events、trend。事件按组次和开始时标读取。趋势为本人此前最多 5 份同动作、视角、规则版本、计划时长的完整有分报告，接口按新到旧，页面按时间排列并追加本次 |
| POST /workouts/:id/actions | 新 action 为 import_pose。传 version、move_id、pose_session_id、imports。仅本人进行中原动作和已结束完整关联会话可用。复用阶段 13 版本锁、摘要重试、休息和重新统计。整批原子写入，不修改计划或手帐 |

关联创建示例

```json
{"action_type":"squat","view_angle":"front","workout_id":21,"move_id":35}
```

报告字段节选

```json
{"session_id":92,"workout_id":21,"move_id":35,"rule_version":"squat-v1","data_status":"complete","total_reps":2,"valid_reps":1,"sets":[{"set_index":0,"reps":2,"valid_reps":1,"min_angle":90,"duration_ms":2200}],"issue_events":[{"set_index":0,"rep_index":2,"code":"knee_valgus","severity":"high","started_at_ms":5100,"duration_frames":5}]}
```

确认合并第 1 组并追加第 2 组的请求示例，来自另一份含两组的报告

```json
{"action":"import_pose","version":3,"move_id":35,"pose_session_id":93,"imports":[{"set_index":0,"set_id":71,"mode":"merge","reps":2},{"set_index":1,"mode":"append","reps":1}]}
```

- 每批 1–50 项，每动作最多 50 组。fill 填待记录组，merge 合并非待记录组，两者均指定稳定 set_id。append 追加并省略 set_id。保留不导入的来源无需提交。深蹲与俯卧撑传 reps 整数 1–10000，平板传 duration_seconds 整数 1–86400，例如 `{"set_index":0,"set_id":72,"mode":"fill","duration_seconds":13}`。无次数或平板不足 1 秒时只支持手填。响应组含 pose_session_id 和 pose_set_index。
- 身份从认证上下文取，ADMIN 不例外。非法参数 400，侧面外展等非法事件 400 POSE_EVENT_INVALID，越权或不匹配资源 404，seq 内容冲突 409 POSE_EVENT_SEQ_CONFLICT，版本冲突、重复来源、未明确合并或不完整报告 409 WORKOUT_CONFLICT。最近一次原样重试返回已提交的结果。见[错误码](error-codes.md)。

## 测试与证据

修改前基线在各自目录执行。Go 的 `go test ./internal/pose/... ./internal/workout -count=1` 通过，未配置隔离库的用例不算集成通过。Python 的 `uv run python -m pytest -q -k pose` 为 7 通过。前端 `npm.cmd run test` 为 16 文件 66 通过。

最终 Go 全量测试设置 LEFIT_DATABASE_DSN 指向 phase14_blank，LEFIT_PHASE10_TEST_DSN、LEFIT_PHASE12_TEST_DSN、LEFIT_PHASE13_TEST_DSN 分别指向上述三个同名阶段隔离库。没有连接日常服务。uv 与 Go 默认缓存受沙箱限制，使用获准的本机项目环境重跑。

| 目录 | 实际命令 | 本轮结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 通过。另跑 `go test ./... -count=1 -json` 核对顶层 292 通过、11 跳过，含 10 项 Redis 依赖和单独运行的桌面用例 |
| backend-go | `go test ./internal/workout -run TestPose -count=1` | 两个新增 MySQL 集成用例通过。点评超时断言加入后在全量中复验 |
| backend-go | `go test ./internal/workout -run TestPoseDesktop -count=1 -v -timeout 180s` | 单独启用通过，最后一轮约 33 秒，捕获 6 次事件请求，含重放 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest` | 133 通过，7 跳过。知识评估和意图评估各 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 17 文件、74 项通过 |
| frontend | `npm.cmd run lint` | 最终无错误或警告 |
| frontend | `npm.cmd run build` | 1687 模块，主 JS 2182.32 kB，gzip 693.13 kB。Vite 仍提示大于 500 kB |

### 离线关键点、语音与上报

- `tracking.test.ts`、`stateMachine.test.ts`、`rules.test.ts`、`setup.test.ts` 使用合成坐标和时间戳。深蹲和俯卧撑验证上位、两帧抖动、低可见性、缺帧 1.2 秒、重新稳定、计数恢复和新组重置。半蹲和 95° 俯卧撑分别标记 shallow_depth、shallow_rep。已有用例覆盖超时废弃、左右问题与侧面外展禁用。
- 平板以 100 毫秒间隔输入。就位及稳定后累计 1000 毫秒，抖动段累计 0，缺失三维关键点、长间隔及新组重新稳定前均为 0。离开时清空跟踪窗口，保留确认过的计数。超过 500 毫秒视为跟踪中断，未改规则库阈值。
- 三动作各验证低优先级持续时间、较高级别抢占、同码去重、冷却后再次提示和静音文字回退。使用 speechSynthesis 替身，未试听真实系统语音。队列测试覆盖 200 批上限、重放顺序、等待正在提交的批次、最后一批失败时保留并禁止提前结束。

### Go、MySQL 与 AI 边界

- TestPoseImportMySQL 从自由训练添加目录动作。拒绝另一用户、错误动作、未知组号和另一用户的会话。相同批次重放无新增，修改同 seq 返回冲突。两组 4 次、2 次有效、2 个高级别事件。带截止时间的点评替身返回 context.DeadlineExceeded，报告仍有统计和分数，点评为空。Python 用例验证不完整统计在调用模型前被拒，侧面俯卧撑虚构肘外展结论被拒。
- 先追加再试图直接覆盖手填组，整批回滚，原 15 kg × 9 未变。明确 merge 至 2 次，另追加 1 次无重量组，容量 30 kg。相同请求重试不增加版本，再用新版本重复导入返回 409。结束后 ActualTraining 和所选日 Overview 都是 1 次、2 个完成组。日页通过阶段 13 的只读摘要组件和该接口回归，未用浏览器重新走完整手帐编辑页。
- TestPosePlankAndDegradationMySQL 从 seq=2 开始，已收到的 12800 毫秒保留，评分为空，禁止导入，AI 姿态摘要不可用。后两次相同条件完整报告可比，趋势排除缺包记录。确认改为 13 秒后，次数和容量均为空。额外传次数被拒。侧面俯卧撑上报 flare_elbow 被拒。聚合测试另覆盖组号、次数序号缺口。原姿态过期、重放及阶段 13 自由手填、并发和更正测试随全量通过。

### 桌面浏览器

- 复跑需全新迁移到 17 的 lefit_phase13_test，配置 LEFIT_PHASE13_TEST_DSN。该测试会追加合成用户和带测试来源的已发布目录夹具，仅用于该专用库。frontend 已安装项目依赖。Node 可解析 playwright，外置依赖可用 NODE_PATH 指向包含 playwright 的 node_modules。设置 `$env:LEFIT_POSE_DESKTOP='1'`。本机 Playwright 缺少其默认 1234 浏览器，设置 LEFIT_CHROMIUM 为已安装的 1248 无头 Chromium 可执行文件绝对路径。执行表中 TestPoseDesktop 命令。测试自行启动回环 Gin 和 Vite，退出后关闭。
- Chromium 1440×960，真实 Vue、Go 姿态和训练路由、MySQL。认证上下文及刷新响应为测试替身。第一段使用 Chromium 虚拟摄像头，模拟 NotAllowedError，阻断本地 .task 以触发加载失败，恢复资源后由本地 MediaPipe WASM 对测试画面推理，未检测到人体时不计数。模拟 visibilitychange 和 pagehide，检查暂停、失败、隐藏和离开后轨道 ended。真实硬件和操作系统权限弹窗没有实测。
- 后续仅在测试页替换 MediaPipe 输出为合成关键点。用回车开启相机，深蹲暂停恢复并完成一次，拦截事件请求模拟断网。恢复后重试，断言同一 JSON 批次，刷新报告，将建议 1 次改为 2 次并确认，返回原动作、结束、从组回看及浏览器后退。侧面俯卧撑半程 1 次，没有外展事件。独立平板最终有效 1552 毫秒，无导入控件。另一次已上报的深蹲刷新后按中断结束，无质量分明细。
- 最后查库该用户共 4 份报告，其中一次降级，上海日期 2026-12-16 只有 1 场结束训练、1 个完成组、2 次、来源组号 0，重量及容量均为 NULL。临时 MySQL 已正常关闭。
- **网络检查与修复**　首次浏览器测试发现固定版本 MediaPipe 关闭时尝试向 odml.pa.googleapis.com 发送日志，复查为 140 字节 protobuf 请求。首次测试未确认远端是否收到，当时使用虚拟设备，无真人画面。将部署配置已有的 connect-src 限制同步到前端 HTML。最终测试明确收到该端点的 CSP 拦截事件，无外部网络请求通过检查。脚本检查请求来源、内容类型、大小及媒体和关键点相关标识，未见视频、图片或原始坐标载荷。没有保存相机截图、帧或录像。
- 其余本轮修正包括平板错误显示墙钟时间、无人体帧未通知状态机、暂停未释放摄像头、异步加载晚到、最后一批失败仍结束、队列溢出时误删下一批、非整数事件时标、Python 测试异常字段和前端格式警告。

## 变更清单与复用入口

路径相对项目根目录，排除构建产物和工具缓存。

| 路径 | 文件 |
|---|---|
| backend-go/migrations | 000017_pose_workout.up.sql、000017_pose_workout.down.sql |
| backend-go/internal/pose | dto/dto.go、handler/handler.go、model/pose.go、repository/repository.go、service/aggregate.go、service/aggregate_test.go、service/comment.go、service/events.go、service/service.go |
| backend-go/internal/workout | model.go、service.go、pose.go、pose_test.go |
| ai-service | app/agents/pose_report.py、tests/test_pose_report.py |
| frontend | index.html、scripts/pose-desktop.cjs |
| frontend/src | api/pose.ts、types/pose.ts、types/workout.ts |
| frontend/src/pose | landmarks.ts、poseFixtures.ts、rules.ts、setup.ts、stateMachine.ts、tracking.test.ts |
| frontend/src/composables | usePoseCamera.ts、usePoseReporter.ts、usePoseReporter.test.ts、useSpeechFeedback.ts |
| frontend/src/components/workout | MovePanel.vue、PoseImport.vue、SetRow.vue、workout.test.ts |
| frontend/src/views/user | PoseHomeView.vue、PoseSessionView.vue、PoseReportView.vue、WorkoutView.vue |
| 文档 | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md、docs/phase-07-api.md、docs/pose-limitations.md、docs/phase-14-acceptance.md |

- 后续可复用 PoseEngine.track 与 interrupt、相机和语音生命周期、事件重放、本人报告读取、PoseImport 预览、workout.Change 事务及 TestPoseDesktop。保持训练事实只从结束的 workout 统计。未实现自动调课或真人教练。
- [真人动作验证模板](pose-limitations.md#7-真人动作验证记录模板)按动作、机位、帧率、遮挡、人工标注、系统输出及误计漏计填写。低帧率、多人或部分出画可能影响判断。机位由用户选择，系统不测照度。未同步事件仅在内存，刷新会丢失。已有服务端批次的中断会话允许按不完整报告结束，不会从 1 重新发包。没有服务端批次时只能重新就位开始。
- 未实测真实账号和令牌刷新、Redis、PostgreSQL、OSS、外部模型、真实摄像头及真人动作、语音设备、生产 HTTPS 或负载。真实模型需另在获准环境验证点评时延和内容，真实动作按模板现场标注。本轮无需生产发布。
