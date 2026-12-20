# 阶段 07 验收记录

> 日期：2026-12-04
> 环境：Windows 11、Go 1.27.3、Node 24.15.0、Python 3.13.2、MySQL 8.0.36（127.0.0.1:3307）、`@mediapipe/tasks-vision@1.3.0`
> 结论：构建、自动化测试、真实 MySQL 会话/报告链路通过；浏览器验证了姿态首页、规则版本拉取、视角限制提示、会话创建、摄像头拒绝路径、报告页、档案页历史和管理端规则页。真实摄像头关键点推理、语音、真实 AI 点评未执行，见“未执行/限制”。

## 1. 迁移

```text
go run ./cmd/migrate down 1  -> version: 11 dirty: false
go run ./cmd/migrate up      -> version: 12 dirty: false
go run ./cmd/migrate version -> version: 12 dirty: false
```

`SHOW TABLES LIKE 'pose%'` 返回：

```text
pose_event_batches
pose_issue_events
pose_rep_events
pose_reports
pose_rule_configs
pose_session_sets
pose_sessions
```

三个默认 published 版本：`squat-v1`、`pushup-v1`、`plank-v1`；`JSON_EXTRACT` 校验 `frame_margin=0.05`、`heel_lift_ratio=0.08`、`flare_elbow.unsupported_views=["side"]`。

## 2. 构建与自动化测试

| 项目 | 命令 | 结果 |
|---|---|---|
| Go 构建 | `go build ./...` | 通过 |
| Go 静态检查 | `go vet ./...` | 通过 |
| Go 全量测试 | `go test ./... -count=1`（真实 `LEFIT_DATABASE_DSN`） | 全部包通过 |
| Pose 包测试 | `go test ./internal/pose/... -v` | **21 passed**，含 4 个真实 MySQL 用例 |
| Python lint | `uv run ruff check app tests` | All checks passed |
| Python 测试 | `uv run python -m pytest -q` | **122 passed, 6 skipped** |
| 前端类型检查 | `npm run typecheck` | 通过 |
| 前端测试 | `npm run test` | **47 passed** |
| 前端 lint | `npm run lint` | 通过 |
| 前端构建 | `npm run build` | 通过；主 chunk 2,119.95 kB（既有体积警告） |

Pose 包真实 MySQL 用例：

```text
--- PASS: TestSeededRuleConfigsValidate (0.04s)
--- PASS: TestRealSessionEventsAndFinish (0.07s)
--- PASS: TestRealSessionExpiryCreatesDegradedReport (0.04s)
--- PASS: TestRealFinishAfterMaxDurationIsExpired (0.04s)
--- PASS: TestBuildFinishSquatQualityBreakdown
--- PASS: TestBuildFinishPlankUsesPlannedDuration
--- PASS: TestBuildFinishMarksSeqGapAsDegraded
--- PASS: TestBuildFinishNoRepsHasNoScore
--- PASS: TestBuildFinishPlankZeroDenominatorHasNoScore
--- PASS: TestGenerateCommentSavesStructuredComment
--- PASS: TestGenerateCommentSkipsDegradedReport
```

`TestRealSessionEventsAndFinish` 验证：创建会话 → 上报 1 次（min_angle=90）→ 重复 seq 返回 duplicate → finish 质量分 100 → 重复 finish 返回同一 report ID。
`TestRealSessionExpiryCreatesDegradedReport` 验证：将 `started_at` 回拨 61 分钟 → `ExpireSession` → 会话 `expired`、报告 `degraded`、`quality_score=null`。`TestRealFinishAfterMaxDurationIsExpired` 验证：超时后直接 finish 也会被强制为 `expired` + `degraded`，不会产出完整质量分。

前端 24 个姿态相关用例：

```text
src/pose/stateMachine.test.ts (6)
src/pose/angles.test.ts (5)
src/pose/rules.test.ts (5)
src/pose/setup.test.ts (4)
src/composables/usePoseReporter.test.ts (4)
```

覆盖 3 帧滞回、1 帧抖动过滤、深蹲/俯卧撑计数、8 秒丢弃、半蹲计入并标记 `shallow_depth`、平板 2 秒启动/1.5 秒暂停、膝内扣、`flare_elbow` 侧面禁用、平板 head_drop、离线队列上限 200、重放与 finish/flush 竞态。

## 3. 07.5 对照

| # | 条款 | 结果 | 证据 |
|---:|---|---|---|
| 1 | 录制关键点序列回放验证三动作状态机、抖动过滤、无效动作、视角限制、规则事件 | **通过（自动化）；真实动作视频未执行** | `stateMachine.test.ts` 验证深蹲/俯卧撑阈值、3 帧滞回、1 帧抖动、8 秒丢弃、平板启动/暂停；`rules.test.ts` 验证膝内扣、半蹲 `shallow_depth`、平板 head_drop、`flare_elbow` 侧面禁用；真实 MediaPipe 用静态人物图验证关键点、骨架、就位检测与规则事件；未用真实深蹲视频验证完整计数 |
| 2 | 同一组 per-rep 数据质量分三项可复现，high/幅度/姿势不重复扣分；半蹲计次并标 `shallow_depth`；平板按 `planned_duration_ms`，分母为零不产出完整分 | **通过（自动化）** | `TestBuildFinishSquatQualityBreakdown` 期望 64.4（high 与 shallow 均不进入姿势项）；`TestBuildFinishPlankUsesPlannedDuration` 期望 63.2；`TestBuildFinishNoRepsHasNoScore`；`RepCounter` shallow 用例 + `rules.test.ts` 半蹲 `shallow_depth` 事件；真实 API report 6 质量分 100 |
| 3 | 摄像头拒绝、设备不支持、模型加载失败、页面隐藏、停止、网络中断恢复均有明确路径；停止后释放轨道与推理器 | **部分通过** | 摄像头拒绝已真实触发；物理摄像头可打开（1280×720@30fps），下半身出画被误报“光线不足”，已修复为先判断出画并新增 `setup.test.ts` 4 用例；独立 Chrome 假设备完成真实 MediaPipe 推理、骨架与停止释放（`Graph finished closing successfully`）；设备不支持/模型加载失败/页面隐藏未单独触发，代码路径存在；网络中断由 `usePoseReporter` 单测模拟重放 |
| 4 | `seq` 重放幂等、结束后拒绝写入、离线缓存上限、`rule_version` 可回查、`degraded` 报告不假装完整 | **通过（自动化+真实 DB）** | 真实 MySQL duplicate 用例；finish 后再次上报返回 `POSE_SESSION_NOT_ACTIVE`；`TestRealSessionExpiry...`/`TestRealFinishAfterMaxDurationIsExpired`；`usePoseReporter` 200 上限与 finish/flush 竞态；报告与会话保存 `rule_version`；`degraded` 报告 `quality_score=null` |
| 5 | AI 点评引用真实统计、带局限说明、不含医疗结论/虚构提升指标 | **通过（修复后）** | 首次真实验收发现一次输出在伤病未确认时写成“目前无伤病记录”；已加强提示词并增加 Python 确定性守卫（禁止“无伤病/没有伤病记录/无医生限制”），补 `test_pose_report_rejects_no_injury_claim_when_unconfirmed`；真实 DeepSeek 复测 2/2 均写“伤病状态尚未确认”，且引用 0 次/5 秒/1 类问题 |
| 07.4 | 档案页接入姿态历史、动作筛选、报告回看、最近问题摘要 | **通过（浏览器）** | `/profile` 显示“姿态课程”、筛选按钮、深蹲报告 100 分；点击可进报告页 |

## 4. 浏览器验证记录

1. `/pose`：显示动作选择、视角选择；规则版本 `squat-v1`；最近报告空状态。
2. 切换到俯卧撑：规则版本变为 `pushup-v1`，建议视角变为“侧面”，并显示“当前视角不支持以下规则：肘部向外打开（flare_elbow）”。
3. 点击开始俯卧撑：创建会话 `id=6`，跳转 `/pose/session/6`；无摄像头权限时显示“摄像头权限被拒绝，请在浏览器设置中允许后重试”，未开始计数。
4. 通过真实 API 创建深蹲会话 `id=7`、上报 2 次、finish：报告 `id=6`，质量分 100，有效次数率/幅度达标率 100%，姿势类问题 0；AI 点评为 `null`（Python 服务未启动）。
5. `/pose/reports/6`：显示质量分 100、三项明细、分组表、问题空状态、“点评暂不可用”和局限说明。
6. `/profile`：显示姿态课程历史（深蹲 · 2026/12/4 · squat-v1 · 100）与“去训练”。
7. `/admin/pose-rules`：显示 `squat-v1` published、不可修改；打开“从当前版本建草稿”对话框，版本号与 JSON 预填；未实际发布新版本。

## 4.1 真实 MediaPipe 与真实模型点评补充（2026-12-04 晚）

浏览器 pane 的摄像头权限为 `denied`，因此使用独立 Chrome + `--use-fake-device-for-media-stream` + `--use-file-for-fake-video-capture=tmp-pose.y4m` 做真实推理验证。输入素材为 MediaPipe 官方 `pose.jpg` 静态人物图（非真实深蹲视频），不修改应用代码。

日志与结果：

```text
Graph successfully started running.
pose-camera: 训练中；HUD 显示“阶段 up”、0 次、左右膝角度差异较大、脚跟抬起
events request  seq=1 ... valid_duration_ms=4960 ... -> 200
events request  seq=2 ... issues=[asymmetry, heel_lift] -> 200
Graph finished closing successfully.
Report id=14, quality_score=null, data_status=complete
issues: asymmetry medium ×1 (50%), heel_lift low ×1 (50%)
AI 点评：真实 DeepSeek 返回，引用 0 次、约 13 秒、有效时长、2 类问题，并提示样本不足与档案缺失
```

截图见 `docs/phase-07-pose-camera.png`：视频画面、完整骨架线、关节白点、HUD 与规则提示。

本轮验证发现并修复了 4 个真实缺陷：

1. `PoseSessionView` 未把 `camera.videoRef`/`canvasRef` 绑定到模板 ref，导致 `videoRef.value` 为空；已显式解构绑定。
2. 事件 `valid_duration_ms` 由 `performance.now()` 差值产生小数，后端 `int64` 校验返回 400；已在引擎输出处取整。
3. `finish()` 在 `sendNow()` 触发的 flush 尚未完成时调用结束接口，最后一批问题事件 409 丢失；已改为共享同一个 flush Promise，并补回归测试。
4. 骨架只在推理帧绘制，下一帧视频重绘会擦除；已缓存最近关键点并在每个 RAF 重绘骨架。
5. 物理摄像头下半身出画时被误报为“光线不足”；已调整 `checkSetup` 判断顺序并补 `setup.test.ts`。

## 4.2 真实物理摄像头诊断（2026-12-05）

独立 Chrome（`--use-fake-ui-for-media-stream`，未使用假设备）成功打开本机 `Integrated Camera`，实际输出 1280×720@30fps。进入深蹲会话后就位检测失败，页面提示“光线不足，请面向光源”。采集到的关键点数值表明这不是光照问题：

```text
低可见性索引：23/24（髋）、25/26（膝）、27/28（踝）、29/30（脚跟）、31/32（脚尖）
visibility：0.01–0.06
x：约 0.35–0.64
y：约 1.78–3.49（归一化画面范围为 0–1）
```

这些关键点已远在画面下边界之外，属于**下半身未完整入镜**，MediaPipe 对外推点给出极低 visibility。修复前 `checkSetup` 先判断 visibility、后判断 `insideFrame`，因此把“下半身出画”误报成“光线不足”。判断顺序已修复：`checkSetup` 先判断关键点是否在画面内，再判断可见性；新增 `setup.test.ts` 覆盖“出画+低可见性”“仅低可见性”“缺关键点”三种情况。

按用户要求，真实摄像头进一步训练测试暂缓到项目全部完成后；本次未保存或上传任何摄像头画面。

## 5. 未执行 / 已知限制

- **真实物理摄像头已打开并完成设备诊断**（Integrated Camera 1280×720@30），但下半身未入镜导致就位失败；完整动作计数仍待后续验证。浏览器 pane 权限为 denied，假摄像头 + 静态人物图已验证 MediaPipe 推理链路。
- **真实录制关键点序列未提供**：测试 fixture 为合成坐标，验收记录明确不称其为“录制”。
- **语音反馈未实测**：`speechSynthesis` 路径未在真实浏览器播放验证。
- **真实 AI 点评已验证并修复一次伤病表述缺陷**；仍未做多轮模型稳定性/安全评测。
- **生产 HTTPS、摄像头设备兼容性未验证**：属于阶段 09 部署前提。
- **管理端发布新规则版本未真实执行**：仅验证页面与草稿对话框；发布时间不可变、旧版归档由服务层单测与真实 DB 种子校验覆盖。
- 浏览器验证使用了临时本地账号与会话/报告，验证后已删除（`pose_e2e_01`、`pose_admin_e2e` 及会话 6/7）。