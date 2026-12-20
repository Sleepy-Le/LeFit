# UI-04 · 沉浸式训练验收

2026-12-19，Windows 本地。以下范围通过。仅实施 [UI-04](../../ai-prompts/ui/04-workout.md)，复用 UI-00 主题、公共导航、UI-01 登录回跳、UI-02 首页及 UI-03 手帐饮食。未进入 UI-05，未改后端、数据库结构、部署、主线验收记录或发布环境。

## 浏览器实拍

以下为 Chromium 156.0.8078.4 加载本地 Vite 生产构建的单视口截图。UI-04 脚本在浏览器网络层提供隔离 USER、虚构已采纳计划和有状态接口替身。手机为触控模拟。截图不含真实账户、请求体或签名链接。

| 场景 | 电脑 1440×900 | 手机 390×844 | 手机 360×800 |
| --- | --- | --- | --- |
| 开练前风险与计划来源 | [电脑](start-1440.png) | [390](start-390.png) | [360](start-360.png) |
| 当前组与休息倒计时 | [电脑](active-1440.png) | [390](active-390.png) | [360](active-360.png) |
| 暂停与恢复 | [电脑](paused-1440.png) | [390](paused-390.png) | [360](paused-360.png) |
| 浅色结束总结 | [电脑](finished-1440.png) | [390](finished-390.png) | [360](finished-360.png) |
| 横屏自由训练、无示范 | — | [844×390](landscape-390.png) | [800×360](landscape-360.png) |

![电脑当前组](active-1440.png)

![手机当前组](active-390.png)

![电脑暂停](paused-1440.png)

![手机暂停](paused-390.png)

## 依据与文件

已打开 [访客](../../ai-prompts/ui/references/guest-preview.png)、[登录](../../ai-prompts/ui/references/login-modal.png)、[首页](../../ai-prompts/ui/references/home-v2.png)、[训练](../../ai-prompts/ui/references/training-v1.png) 四张定稿，核对项目说明、阶段 19 追溯、20–25 验收、UI-00 至 03 交接、隐私 gate 和训练状态处理。当前目录无 Git 元数据，未发现适用的 AGENTS.md。改前 UI-03 已完成手帐饮食，训练为浅色逐组表单，计时器随整个页面运行，网络错误可直接重试。下表为源码与证据增量，路径相对项目根。

| 原文件或新增文件 | 改后 |
| --- | --- |
| frontend/src/layouts/UserLayout.vue | 复用授权、待确认条款和跨标签同步，仅实际执行或暂停时切换布局与导航。用途关闭后提示不会自动结束或放弃 |
| frontend/src/views/user/WorkoutView.vue、新增同目录 workout.css | 本人训练入口、状态控制、当前组、前后台核对、离开保护、浅色总结、响应式布局 |
| frontend/src/components/workout/SetRow.vue、MovePanel.vue | 加减与直接输入、目标与实际分离、组进度、草稿、各组与历史跳转、原有增减替换及更正入口 |
| frontend/src/components/workout/PoseImport.vue | 窄屏换行，导入失败后需重新读取并再次核对 |
| frontend/src/components/workout/workout.test.ts、frontend/scripts/pose-desktop.cjs | 新增暂停锁定与时长提交测试，更新手动完成按钮名称，保留业务断言 |
| 新增 frontend/scripts/ui-04.cjs、docs/ui-acceptance/04/ | 三视口交互回归、本记录及 14 张实拍 |

原 AddMove、WorkoutSummary、format.clock、类型和 API 继续复用。计划和训练来自 /training-plans 与 /workouts，按服务端训练 ID、version、动作 ID 和组 ID 提交。训练及姿态需本人登录、条款已确认、有效健康授权。仍按服务端 training_date 归档。执行页按首个待完成组定位，手动路径仍可在下方逐组操作。暂停只允许恢复、结束或放弃。结束至少需一组已完成。已结束可更正，已放弃只读。

## 复测与实际结果

在 frontend 分别执行下列命令。沿用前序本机 Playwright 和 Chromium，导航回归写入临时目录以保护既有证据。

~~~powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
node scripts/ui-04.cjs
$env:LEFIT_UI00_SCREENSHOTS = (New-Item -ItemType Directory "$env:TEMP/lefit-admin-$(Get-Random)").FullName
node scripts/ui-00.cjs
~~~

类型与 lint 通过，24 个测试文件共 119 项通过。构建成功，Vite 提示部分压缩后分块超过 500 kB，未改分包。UI-04 三端各 13 次训练写请求，含主动故障注入。访客刷新预期 401，两次保存分别在处理前和处理后断网。前端无额外控制台错误、警告、页面异常或未匹配 API。UI-00 三端均报告 0 个问题，含导航断点、键盘回焦、用户与管理员隔离、管理布局。回归脚本只在测试进程注入数据。

| 操作与预期 | 实测 |
| --- | --- |
| 访客点示例训练，登录前后不自动开练 | 浅色预览上打开登录，回到本人训练入口。健康关闭时训练读取为零，模拟授权变更后显示风险提示、AI 标识和计划编号，主动按 Enter 才开练 |
| 按计划填写重量次数并断网，重试及连点 | 先读详情，版本未变时保留输入。手动重试双击只提交一次。刷新仍显示已存进度及剩余休息，触发可见性恢复后重新读取详情 |
| 加重、查看各组后返回、暂停恢复 | 当前组值保留，暂停计时冻结且表单禁用。恢复继续，提前填写下一组后，即使上一组已入账但响应丢失，重新读取仍保留下一组草稿，完成数为二 |
| 跳过一组、完成计时动作、查看总结 | 末组后给出下一步，结束后显示三组完成、一组跳过，恢复浅色和公共导航 |
| 无计划开始，手动加自定义动作，取消离开再保存并返回 | 无匹配教学时显示说明，无播放键。取消离开保留输入，保存后退出再返回能恢复记录 |
| 模拟跨标签撤回健康授权，再恢复并尝试放弃 | 训练界面卸载，写请求未增加。取消放弃无写入，明确确认后变为浅色已放弃。进入首页、退出至访客均无训练界面残留 |
| 点击、触控、键盘、滚动、缩放 | 三视口均无整页横向溢出。执行与暂停主按钮均完整进入首屏。125% 根字号未出现横向溢出。360 使用减少动画。横屏可滚动，手机可用高度缩到 390px 后输入仍可滚入视口并命中，主按钮随内容滚动 |

### 本地服务联调

使用独立 MySQL 8.0.36 回环实例，端口 35404，全新 lefit_phase13_test 库，临时合成账号。复测前仅将 LEFIT_DATABASE_DSN 和 LEFIT_PHASE13_TEST_DSN 指向该隔离库，保留上面的 Chromium 与 NODE_PATH，切至 backend-go 执行以下命令。Go 测试自行建立 httptest 服务及身份夹具。勿指向日常库或生产库。

~~~powershell
go run ./cmd/migrate up
$env:LEFIT_CYCLE_DESKTOP = '1'
$env:LEFIT_POSE_DESKTOP = '1'
go test ./internal/workout -run 'TestCycleDesktop|TestPoseDesktop' -count=1 -v -timeout 180s
go test ./internal/workout -run 'TestWorkoutMySQL|TestSwapAndFreeMySQL|TestFreeSwapAndRollbackMySQL|TestValidationAndVolume' -count=1 -v
~~~

迁移至 24，dirty=false。六项通过。cycle-desktop.cjs 验证周历读取与写入失败、调整依据、接受与撤销、按当前版本开练、刷新和后退，持久化 4 次。pose-desktop.cjs 覆盖模拟授权拒绝、深蹲暂停、报告核对导入、刷新去重、返回原动作、结束和更正，以及俯卧撑拒绝后手填、平板支撑导入。最初手填按钮定位失败，明确无障碍名称后复跑通过。其余四项覆盖训练持久化、替换、自由训练、回滚和容量校验。临时实例已正常关闭。

## 对照差异、边界与恢复

- 对照训练 V1，保留深色、亮绿、桌面双栏与手机单栏。当前 Exercise 仅有 steps、source 和可选 pose_code，未提供匹配视频或照片。按动作 ID 展示文字教学，支持的动作可从各组卡片进入姿态教练。未使用定稿人物、假播放键或器械照片。曲线与计时图标为本地手绘 SVG，沿用项目 LeFitLogo。
- 保留 RPE、热身、徒手、跳过、减组及反馈。实拍发现焦点框贴近单位、横屏说明靠下和桌面暂停主按钮越过首屏，已调整下划线焦点、横屏对齐和间距并复测。较长文本和横屏需要滚动。
- 未测实体手机、系统软键盘、真实摄像头、外部模型或生产网络。软键盘采用缩短可用视口模拟，授权同步使用 storage 事件，未做两台真实设备并发操作。尚未提交的草稿只在当前页面内存中，确认离开、刷新或撤回后不保留。重新进入今日训练可返回服务端已保存的训练，提交结果不确定时先核对记录。
- 如需回退，从改前备份恢复表内既有文件，移出新增样式和测试脚本并重新构建，保留验收证据。无需回滚业务库、撤销授权或删除训练记录。
