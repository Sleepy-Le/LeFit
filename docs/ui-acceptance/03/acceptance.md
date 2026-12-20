# UI-03 · 手帐与饮食验收

2026-12-19，Windows 本机。UI-03 在以下范围内通过。沿用 UI-00 全局设计系统、桌面导航和手机底栏，保留 UI-01 认证与 UI-02 个人首页。未进入 UI-04，未改后端、数据库结构、部署或主线验收记录，未发布。

## 实拍

以下 27 张为 Vite 生产构建在 Chromium 156.0.8078.4 的单视口截图。手机为触控模拟。使用隔离的虚构 USER、合成正文和本地接口替身。图片由文件地址接口返回测试素材，无真实用户内容。

| 场景 | 电脑 1440×900 | 手机 390×844 | 手机 360×800 |
| --- | --- | --- | --- |
| 手帐保存回看 | [1440](journal-1440.png) | [390](journal-390.png) | [360](journal-360.png) |
| 月历 | [1440](calendar-1440.png) | [390](calendar-390.png) | [360](calendar-360.png) |
| 生活照确认 | [1440](photo-1440.png) | [390](photo-390.png) | [360](photo-360.png) |
| 手帐版本冲突 | [1440](conflict-1440.png) | [390](conflict-390.png) | [360](conflict-360.png) |
| 饮食与营养 | [1440](food-1440.png) | [390](food-390.png) | [360](food-360.png) |
| 手动录入 | [1440](manual-1440.png) | [390](manual-390.png) | [360](manual-360.png) |
| 食物照确认 | [1440](meal-1440.png) | [390](meal-390.png) | [360](meal-360.png) |
| 识别失败 | [1440](retry-1440.png) | [390](retry-390.png) | [360](retry-360.png) |
| 份量修改后待核对 | [1440](review-1440.png) | [390](review-390.png) | [360](review-360.png) |

![电脑手帐](journal-1440.png)

![手机手帐](journal-390.png)

## 范围与实施顺序

已读[共同要求](../../ai-prompts/ui/README.md)、[任务书](../../ai-prompts/ui/03-journal.md)，实际逐张打开访客预览、登录弹窗、手帐首页 V2 和训练 V1。核对 [UI-00](../00/acceptance.md)、[UI-01](../01/acceptance.md)、[UI-02](../02/acceptance.md)、[项目说明](../../../README.md)、[阶段 19](../../phase-19-traceability.md)、[阶段 25](../../phase-25-acceptance.md) 及阶段 20 至 24 相关记录。未发现适用的 AGENTS.md，项目根目录无 Git 元数据。

1. 先核对路由、UserLayout、api/privacy.ts 和 [Go 用途门禁](../../../backend-go/internal/privacy/gate.go)。先认证、确认必要条款，再按可用授权挂载受限功能。手写、手填和已有历史原图读取沿用服务端允许路径。训练摘要和营养目标按 health 展示，追问需要 health 和 ai。
2. /checkin/:date? 的 journal、food、#journal-calendar 共用上海日期、日页、打卡、日汇总和月历。切换分区保留编辑器，手机收起月历，往日入口展开。按手帐首页 V2 延续松绿、纸纹和相纸边框，保留编辑工具、授权和来源说明。无定稿对应的独立编辑页按实际操作排版，空态不补示例。
3. 检查 api/cleanImage.ts、api/journal.ts、JournalPhoto、FileImage 和日页服务。生活照和制贴纸需 photo，餐照上传及 /checkin/confirm/:fileId 需 photo 与 vision，润色需 ai。复用本地解码、方向校正和去元数据处理。取消或卸载后中止 SDK 传输并阻止后续文件确认。已到达服务的操作无法由浏览器撤销。
4. 饮食入口优先展示手动录入与餐照操作，确认后返回所选日饮食。全天确认沿用首页每日状态的 diet_complete、版本和保存校验，提供同日定位。手帐和餐照排版均使用相对坐标，移动只计算指针增量。手帐可移出图层，餐照排版保持打卡条目关联。

## 操作、预期与实测

[ui-03.cjs](../../../frontend/scripts/ui-03.cjs) 在三个主视口均通过。每个视口记录 117 次本地 API 请求，包括主动刷新和模拟故障。

| 操作 | 预期及实测 |
| --- | --- |
| 切换访客示例，打开登录写手帐后关闭，再登录并确认待阅条款 | 关闭后仍为第二套示例。确认前无个人读取，进入当天可见正文框，正文和图层为空，未自动保存。另从访客饮食入口登录，手动录入可见 |
| 仅开照片，手写正文、选心情和纸张，切日前取消放弃，旋转到 844×390 再恢复 | 正文保留，未挂载餐照与润色按钮。上传生活照后展示贴纸，改为原图。此时视觉调用 0，保存回读前后营养摘要一致 |
| 触屏或鼠标从非中心点拖动，Enter 微调、方向键回移，缩放、旋转，加文字后置底置顶、移出、撤销重做 | 图层中心约为 43% 和 49%，比例 2.35，旋转 −5°。原视口保存 v1，切到电脑重载改心情保存 v2，恢复原视口重载保存 v3，三版图层逐字段一致。前一天通过月历回看原文 |
| 模拟版本冲突，再主动重新加载。另一标签开启和撤回 AI | 409 保留本地输入，确认放弃才重载。润色后立即编辑标为用户修订，第一次撤销恢复 AI 和引用，第二次恢复原草稿。撤权期间迟到的润色未覆盖输入 |
| 关闭识别时手填 50 g、180–190 kcal。打开识别后选食物照，首轮失败再主动重试 | 手填成功，识别失败仍有手动入口。改为 150 g 后重算，未知置信度须重新勾选，确认后两条打卡。手帐、手填和确认分别模拟连续双击，每次只提交一份。进入每日状态主动声明记全并保存成功 |
| 检查键盘、触摸、竖屏、短屏、弹窗滚动和文字放大 | 360 宽启用减少动画，手机将高度缩至 405，末项聚焦时保存按钮可见。饮食页根字号 125% 和各截图检查无整页横向溢出。修复底栏遮住滚动定位后的确认按钮、类别文字竖排、首屏相片过低、润色与改写合并撤销等问题后复拍 |

最终脚本无未捕获异常、意外控制台告警、未匹配接口或外部访问。匿名刷新 401、版本冲突 409、识别失败 503、主动中止及测试 STS 的 SDK 刷新建议单独排除。仅在贴纸上接管拖动，普通页面和弹窗仍可滚动。原图、餐照使用 [UI-02 测试素材与授权说明](../02/acceptance.md)，纸纹和胶带由 CSS 绘制，书本沿用项目 SVG。

## 复测命令

在 frontend 使用 Node 24.15.0、npm 11.12.1 及已安装的锁文件依赖。Playwright 与 Chromium 路径按本机安装调整。ui-03 重跑会更新本目录图片。

```powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
foreach ($n in '00','01','02') {
  $out = Join-Path $env:TEMP "lefit-ui03-regression-$n"
  New-Item -ItemType Directory -Force $out | Out-Null
  Set-Item -Path "env:LEFIT_UI${n}_SCREENSHOTS" -Value $out
  node "scripts/ui-$n.cjs"
}
node scripts/ui-03.cjs
```

类型检查通过。新增脚本初次 ESLint 因直接 require 失败，改为 createRequire 后复跑通过。Vitest 24 个文件 118 项通过。生产构建通过，姿态静态资源同步 4 项，主 JS 约 2276 kB，gzip 约 737 kB，仍有大分块提示。前序 UI-00、01、02 浏览器回归均通过，覆盖导航、管理员分流、登录回跳、隐私变更、首页选日和往日定位。最后微调编辑间距、撤销与确认区后重跑 UI-03。

### 真实本地服务专项

使用独立回环 MySQL 8.0.36，端口 36873，三个隔离库迁移至 24，dirty 为 false。各 Go 测试启动自己的 Gin 和浏览器脚本。复测时先建三个同名空测试库，限独立实例，沿用以上浏览器环境。在 backend-go 设置临时实例专用 TEST_MYSQL_USER 后运行。

```powershell
$env:LEFIT_PHASE10_TEST_DSN = "$($env:TEST_MYSQL_USER)@tcp(127.0.0.1:36873)/lefit_phase10_test?parseTime=true&loc=Asia%2FShanghai"
$env:LEFIT_PHASE22_TEST_DSN = $env:LEFIT_PHASE10_TEST_DSN.Replace('lefit_phase10_test','phase22_blank')
$env:LEFIT_PHASE23_TEST_DSN = $env:LEFIT_PHASE10_TEST_DSN.Replace('lefit_phase10_test','phase23_upgrade')
foreach ($dsn in $env:LEFIT_PHASE10_TEST_DSN,$env:LEFIT_PHASE22_TEST_DSN,$env:LEFIT_PHASE23_TEST_DSN) {
  $env:LEFIT_DATABASE_DSN = $dsn
  go run ./cmd/migrate up
}
$env:LEFIT_JOURNAL_DESKTOP = '1'
$env:LEFIT_PRIVACY_BROWSER = '1'
$env:LEFIT_SAFETY_BROWSER = '1'
go test ./internal/checkin -run '^TestJournalDesktop$' -count=1 -v -timeout 240s
go test ./internal/auth -run '^TestPrivacyMySQL$' -count=1 -v -timeout 240s
go test ./internal/auth -run '^TestSafetyMySQL$' -count=1 -v -timeout 240s
```

- journal-desktop.cjs 通过。1440×960，真实日页、饮食与 MySQL。追问澄清后 150 g 对应 180–210 kcal，未勾选无法确认。生活照无额外识别，自动排版、草稿、刷新和月历回看通过。登录、文件传输及模型为替身。
- privacy-desktop.cjs 通过。1366 和 390 宽，真实本地登录、授权和撤回。仅开照片时只有生活照选图，虚拟相机释放与拒绝后手填通过。JPEG 36×12 校正至 12×36，测试 EXIF 与定位标记清除，视觉调用 0。
- safety-desktop.cjs 通过。1366 和 390 宽，验证 AI 与本人正文复制差异、引用编号、修订、反馈及低置信度确认。视觉输入为替身。以上三项在最后的局部排版和撤销调整前运行。

**外部验证边界**　没有上传到真实 OSS，未调用真实视觉或润色模型。UI-03 测试运行真实浏览器解码、前端 SDK 和交互，在浏览器内拦截预签、分片和确认，两个文件各观察到一次分片 PUT。未验证真实抠图质量、真机相机、系统软键盘、安全区、其他浏览器、生产网络及负载。跨屏通过同一浏览器上下文切换视口和重载测试，未使用两台物理设备。

## 文件与恢复

[改前清单](before.txt) 204 项，[改后清单](after.txt) 205 项，SHA-256 覆盖 frontend 源码、脚本、静态资源和顶层配置，排除 node_modules、dist 和 debug.log。修改 15 项，新增 1 项。另交付本目录验收文档、清单与 27 张实拍。

| 相对 frontend 的目录 | 文件 |
| --- | --- |
| src/views/user | CheckinView.vue、CheckinConfirmView.vue、HomeView.vue |
| src/components/checkin | JournalCalendar.vue、JournalEditor.vue、StickerCanvas.vue、PhotoPicker.vue、EntryDialog.vue、DailySummaryCard.vue、journal.ts、journal.test.ts |
| src/api 与 src/assets | files.ts、main.css |
| scripts | journal-desktop.cjs 按用途定位选图，ui-02.cjs 支持另存回归证据，新增 ui-03.cjs |

恢复前先备份当前工作副本并核查后续编辑。本机阶段前副本位于 %TEMP%\lefit-ui03-01a28df4 的 src、scripts，15 个修改文件已比对原始哈希。用阶段前版本逐项恢复，将新增脚本移出，再运行四项检查。临时目录可能被系统清理。无需变动业务库或清除账号数据。

