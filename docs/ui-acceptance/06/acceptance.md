# UI-06 · 训练计划与动作指导

2026-12-20，Windows 本地。范围按 [UI-06](../../ai-prompts/ui/06-training.md) 执行。已打开四张定稿，对照共同要求、项目说明、阶段 19 追溯、20–25 验收相关章节、姿态局限和 UI-00 至 05 交接。未发现适用的 AGENTS.md。无 Git 元数据，已保存改前源码和脚本并对照文件哈希。未修改后端、迁移、部署、管理员页面、主线验收或 UI-07，未发布。

## 浏览器实拍

以下为 Playwright 驱动 Chromium 访问本地 Vite 和 Go 测试服务的截图。使用虚构账号、隔离数据和虚拟相机，手机为浏览器视口模拟。周历和报告在手机分别滚动到建议、导入区域，固定导航保留在真实位置。

| 场景 | 电脑 1440×900 | 手机 390×844 |
| --- | --- | --- |
| 周视图与调课差异 | [周历和建议](cycle-1440.png) | [日期条](week-390.png) · [调课差异](cycle-390.png) |
| 器械详情，无可用主图 | [电脑](equipment-1440.png) | [手机](equipment-390.png) |
| 关联动作，相机未开启 | [电脑](camera-1440.png) | [手机](camera-390.png) |
| 深蹲报告，确认前 | [电脑](report-1440.png) | [手机](report-390.png) |

四张定稿没有上述页面的一对一稿。按手帐首页的暖白、松绿主色、浅色卡片和导航选中态延伸，保留来源与风险提示。相机预览使用原始宽高比，画布之外显示计数和纠错。执行和暂停仍交回 UI-04。复用 UI-00 设计变量、用户布局和公共导航，未重做首页或全局菜单。缺图哑铃、相机为本地自绘 SVG，机位图沿用项目原件。无定稿人物、真实相片或写死的个人数据。

## 实施与回归

1. 周历从 training-plans 取已采纳计划，按 cycles 的上海日期、排期和关联训练状态展示。保留周复盘与变更历史。计划动作可进入器械或标准动作搜索。建议列出影响日期、依据、前后差异及输入版本，补上仅换器械的差异。服务端返回 2050 后清掉旧操作面板，手动重载再核对。
2. 器械使用 equipment-categories、equipment、exercises 和 alternatives。手机可折叠条件，返回后等待列表渲染再恢复滚动。图片失败时保留文字步骤。健康关闭的测试用户仍可浏览，追问由原 ResourceAsk 单独判断。
3. 姿态来自 pose 规则、会话与报告，进入前由 UserLayout 检查身份、条款、用途版本与健康权限。确认动作和视角后，单击开启才请求设备。视频和骨架共用镜像和画布尺寸，避免同一帧重复绘制新旧骨架。卸载后停止排队上报及后续结束请求。
4. 报告标明独立分析或关联的训练、动作编号。仅关联时读原 workouts，完整报告、进行中的原动作及有效组才可确认写入。保留纠正、追加、合并、返回动作及来源去重。统计改用可换行的字段列表。AI 点评另查 AI 权限，沿用来源组件和追问门禁。

| 操作与预期 | 实测 |
| --- | --- |
| 在隔离账号单独开启健康，键盘确认排期，跨周返回，模拟读写中断，手动重载、接受、撤销、再次接受后开练 | 浏览器验证 4 次成功动作写入，重载仍为调整后的 2 组，后退能看到进行中。拒绝、过期冲突、暂停和历史未改由 TestCycleTwoWeeksMySQL 另验。 |
| 管理员发布，用户按别名和胸肌搜索，触控折叠筛选并进入详情，查找徒手替代，后退后下架 | 替代结果出现，手机筛选摘要含胸肌，返回滚动误差小于 4 CSS 像素，下架后结果从 3 件变为 2 件。 |
| 拒绝权限、无设备、取消待授权、模型加载失败后重试，隐藏及离开页面 | 对应提示可见。取消后迟到的流、加载失败、暂停、隐藏、pagehide、离开路由均检查轨道结束。仅虚拟摄像头验证本地 MediaPipe 初始化。 |
| 深蹲按 Enter 开启、暂停恢复，断网后重试结束，刷新再修正导入 | 预览时仍可编辑，建议 1 次修为 2 次后确认，刷新显示已导入且无重复输入框。返回原动作后可完成训练并复看报告。 |
| 俯卧撑侧面、平板计时、拒绝相机后手填、独立会话中断 | 侧面不判肘外展，语音由替身接收，平板按有效秒导入，拒绝后手填 6 次。独立降级报告无导入区和质量分明细。 |

## 文件对照

以下路径相对 frontend。改前已有 17 个文件，改后增加 1 个脚本。

- src/views/user/ 下 CycleView.vue、EquipmentListView.vue、EquipmentDetailView.vue、PoseHomeView.vue、PoseSessionView.vue、PoseReportView.vue
- src/components/equipment/ 下 EquipmentCard.vue、ExercisePanel.vue
- src/components/workout/ 下 CycleDiff.vue、PoseImport.vue、cycle.test.ts
- src/composables/ 下 usePoseCamera.ts、usePoseReporter.ts、usePoseReporter.test.ts
- scripts/ 下 cycle-desktop.cjs、catalog-desktop.cjs、pose-desktop.cjs，新增 ui-06.cjs
- 新增 docs/ui-acceptance/06/ 下本记录与上表 9 张 PNG。构建按原流程同步 4 项 WASM 资源。

## 复测环境与命令

在 frontend 依次运行 npm run typecheck、npm run lint、npm test、npm run build。类型、ESLint、24 个文件共 123 项测试及生产构建通过。仍有 Vite 大于 500 kB 的分块提示。

仅使用回环临时 MySQL 8.0.36 实例，端口 35416。新建 lefit_phase12_test 和 lefit_phase13_test，分别按编号顺序导入 backend-go/migrations 的 000001–000024 up.sql。DSN 使用 parseTime=true&loc=Local&charset=utf8mb4，首次未指定 loc 时历史时间比较出现 UTC 和本地时区对象差异。LEFIT_PHASE12_TEST_DSN、LEFIT_PHASE13_TEST_DSN 分别指向上述隔离库，LEFIT_DATABASE_DSN 同后者。勿连接日常库。安装 Playwright 与 Chromium 后，从项目根目录执行以下命令，换成本机对应路径。截图脚本会更新同名证据。

```powershell
$env:NODE_PATH="$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM=(Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
$env:LEFIT_UI06_DIR=(Resolve-Path docs/ui-acceptance/06).Path
$env:LEFIT_CATALOG_DESKTOP="1"
$env:LEFIT_CYCLE_DESKTOP="1"
$env:LEFIT_POSE_DESKTOP="1"
Set-Location backend-go
go test -p 1 ./internal/equipment ./internal/workout -run 'TestCatalogMySQL|TestCycleDesktop|TestPoseDesktop|TestPoseImportMySQL|TestCycle.*MySQL' -count=1 -v -timeout 240s
```

## 结果、限制与恢复

最终 9 项 Go 测试通过，含 cycle-desktop.cjs、catalog-desktop.cjs、pose-desktop.cjs。三条脚本由 Go 建立临时服务后传入端口与夹具参数。使用合成登录身份和站点信息，周历通过隐私页面实际提交健康决定；器械、姿态脚本分别提供健康关闭和开启的权限响应。业务写入走本地 Go 与隔离 MySQL。测试实例已正常关闭。

- 周历、器械详情、相机待机与运行、报告确认逐项切换 844×390、360×800、390×844、1440×900。360 宽另调至 125% 根字号，未发现整页横向溢出。检查键盘 Enter、触屏点击、滚动恢复与底栏。初轮发现长页截图内固定导航穿过正文，改用实际视口分段取证。报告旋转触发固定表格 ResizeObserver 警告，改为分组字段并复跑。测试结束前等待拦截请求完成。
- 最终无脚本捕获的 pageerror。周历夹具进入隐私页时未挂载 /api/v1/rights，出现一次 404，未伪造成功。周历读写断网、器械签名图片、模型加载及姿态事件离线为主动阻断，控制台有资源加载失败。另有 WebGL 警告及 CSP 阻断 MediaPipe 日志的报错，未放宽策略。导入服务测试包含点评超时降级。
- 没有调用真实 AI、OSS 或生产服务。未做跨浏览器、实体手机旋转、安全区、系统软键盘、真人相机精度和中文实际发声验证。合成关键点与分数只验证流程。未重复执行 UI-05 整套追问、UI-07 数据权利或全站回归。
- 临时备份在 %TEMP%\lefit-ui06-a91 的 src 和 scripts 下。恢复前另存后续改动，仅从备份还原清单中的 17 个既有文件，移除新增 ui-06.cjs，重新运行前端检查和构建。临时目录可能随系统清理消失。验收目录可独立归档，无业务库迁移需要回滚。
