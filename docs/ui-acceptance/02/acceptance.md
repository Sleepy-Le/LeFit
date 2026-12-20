# UI-02 · 个人手帐首页验收

2026-12-19，Windows 本机回环环境。已登录用户的首屏改为个人手帐。沿用 UI-00 的全局主题、响应式导航和管理员隔离，保留 UI-01 访客预览与认证弹窗。只接入原编辑器、饮食入口和月历定位，未实施 UI-03。未改后端代码、业务数据库、部署配置或主线验收记录，未发布。

## 实拍与对照

截图来自当前 Vue 构建，使用 Chromium 156.0.8078.4。手机为触控模拟。以下八组使用同一个虚构 USER 的不同记录和授权状态。由 [ui-02.cjs](../../../frontend/scripts/ui-02.cjs) 在本机拦截接口，照片经测试文件 URL 接口及 FileImage 展示。各图均为单个实际视口，未拼接和后期处理。另有真实服务专项，见下文。

| 场景 | 电脑 1440×900 | 手机 390×844 | 手机 360×800 |
| --- | --- | --- | --- |
| 双图手帐、当日安排与饮食 | [1440](home-1440.png) | [390](home-390.png) | [360](home-360.png) |
| 历史空白日 | [1440](empty-1440.png) | [390](empty-390.png) | [360](empty-360.png) |
| 无照片长文 | [1440](long-1440.png) | [390](long-390.png) | [360](long-360.png) |
| 训练已暂停，可恢复 | [1440](paused-1440.png) | [390](paused-390.png) | [360](paused-360.png) |
| 身体状态需先核对 | [1440](safety-1440.png) | [390](safety-390.png) | [360](safety-360.png) |
| 未授权的新账号 | [1440](new-1440.png) | [390](new-390.png) | [360](new-360.png) |
| 另一标签开启健康用途后 | [1440](allowed-1440.png) | [390](allowed-390.png) | [360](allowed-360.png) |
| 另一标签撤回健康用途后，单图与热量范围 | [1440](withdrawn-1440.png) | [390](withdrawn-390.png) | [360](withdrawn-360.png) |

![双图手帐电脑端](home-1440.png)

![双图手帐手机端](home-390.png)

## 范围和依据

已完整阅读[共同要求](../../ai-prompts/ui/README.md)和[本阶段任务书](../../ai-prompts/ui/02-home.md)，逐张查看访客预览、登录弹窗、手帐首页 V2 和训练 V1。以[手帐首页 V2](../../ai-prompts/ui/references/home-v2.png)为个人首页依据。核对了 [UI-00](../00/acceptance.md)、[UI-01](../01/acceptance.md)、[项目说明](../../../README.md)、[阶段 19 追溯](../../phase-19-traceability.md)、阶段 20–24 相关验收和[阶段 25 结论](../../phase-25-acceptance.md)。项目未找到适用 AGENTS.md 或 Git 元数据。

| 实施顺序 | 页面、数据和权限 | 验收结果 |
| --- | --- | --- |
| 1. 身份与授权 | 根路径、USER /home、ReviewTerms、GET /privacy。认证、角色和必要条款先于个人加载，校验版本和各项可用性 | 复核前无首页业务读取，版本过期或失败有重试、设置和手动入口。撤权及切换身份时卸载旧树。其余健康路由仍受保护 |
| 2. 选日与手帐 | 独立上海日期和 GET /food/journal/:date，选取已保存的 body 与至多两张不同的原图。服务端 [visibleLayers](../../../backend-go/internal/journal/page.go) 校验日期、归属与文件状态 | 不显示 draft、示例或推测时间，不自动生成贴纸。正文可进全文，空白日可写第一笔，失败可重试，往日手帐滚到已有月历。公共导航继承合法的所选日 |
| 3. 饮食 | GET /food/summary，服务端仅在健康用途可用时读取档案目标。保留手动录入 | 范围保留上下限，未知值不填零。仅今天、健康可用、热量确定、营养状态 complete 且目标有效时绘环。统计完整性与全天记全声明分开。带来源编号的目标保留来源与举报入口 |
| 4. 每日状态与训练 | 仅健康可用才挂载 DailyCard。所选日读取 daily-state，今天再读取 cycles、workouts、profile。参照 [Go 用途检查](../../../backend-go/internal/privacy/gate.go) | 保留 nextAction 优先级。身体状态暂停前置提示可聚焦到依据，普通暂停进入对应训练详情。问卷、周历差异和追问沿用原路径。首页不会自动开启训练、代授权或提交记录 |

## 浏览器复测步骤与实测

1. 访客切到第二套示例，点击登录并使用无授权新用户，首次模拟授权读取失败。预期只看到重试提示。三视口均未显示示例或个人空态，重试后出现「写第一笔」与授权入口。主动输入并保存一行，再后退可见新正文。整个脚本仅一次手帐 PUT，校验了提交的正文。打开手动录入弹窗后取消。
2. 另一标签进入隐私设置，主动开启健康用途。首页自动刷新，未建档时可填写必要资料。加载同一账号已保存的两张照片和正文，未显示独立草稿。选择前一天及前两天，分别显示空白日与长文。电脑截至三行，手机两行。点「往日手帐」后月历在固定栏之间可见，后退仍保留选日。
3. 挂起前一天的响应并立即回今天，再放行旧响应，今日正文保持不变。模拟暂停训练和安全暂停。前者指向对应训练，后者不显示恢复链接。键盘 Enter 将焦点移到每日状态。填写睡眠后触发窗口 focus，未发起新的每日读取，输入仍在。
4. 分别让每日状态、手帐、饮食、档案、文件地址失败一次。各自重试均恢复。每日状态失败时仍可读手帐。饮食改为范围后保留两端数值，不再绘环。单图状态无空白第二相框。
5. 挂起档案请求，在另一标签撤回健康用途，放行旧响应。训练、目标和问卷没有重现。仍能查看单图手帐、进入原编辑器、打开手动录入。再设为用途暂不可用，确认不访问健康接口。挂起手帐读取并退出，放行后仍为访客页，无旧正文、照片或统计。

### 三种视口的请求类别

| 检查点 | 实际请求类别 | 限制验证 |
| --- | --- | --- |
| 未授权新账号 | 登录、隐私状态及其手动重试、手帐日页、饮食日汇总 | 首页及进入文字手帐和手动记录的过程中，档案、每日、周历、训练、计划、姿态请求均为 0 |
| 允许健康后 | 第二标签的会话恢复、授权、权利和授权历史，首页的隐私、手帐、饮食、每日、周历、训练和档案 | 未自动开练或采纳调整。照片测试另设该账号已有图片记录 |
| 另一标签撤回后 | 授权变更与历史、首页授权复查、手帐、饮食、原图地址 | 无新增健康类请求。仅撤回健康，保留照片用途。历史原图按服务端读取结果显示，没有识别、上传或制图请求 |

UI-02 三个视口均无未捕获异常、意外控制台警告或错误、未匹配接口、外部请求和整页横向溢出。匿名恢复 401、预置故障 503 和主动取消读取在预期内。主按钮高至少 44px，普通竖屏首屏可达。测试了触控、键盘、滚动、125% 根字号、360 宽减少动画和 768、801、844、1024 宽的 390 高短屏。访客与公共导航另测菜单焦点、底栏、页脚、未保存保护、管理员分流和退出。

## 复现环境和命令

Node 24.15.0、npm 11.12.1、Playwright 1.62.1，frontend 已按锁文件安装依赖。以下命令在 frontend 中运行。浏览器脚本使用 Vite preview 提供 dist，关闭项目代理并拦截 API。不同机器可将 NODE_PATH 和 LEFIT_CHROMIUM 换为本地实际安装路径。

```powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
$env:LEFIT_UI00_SCREENSHOTS = Join-Path $env:TEMP 'lefit-ui02-nav'
$env:LEFIT_UI01_SCREENSHOTS = Join-Path $env:TEMP 'lefit-ui02-guest'
New-Item -ItemType Directory -Force $env:LEFIT_UI00_SCREENSHOTS,$env:LEFIT_UI01_SCREENSHOTS | Out-Null
node scripts/ui-00.cjs
node scripts/ui-01.cjs
node scripts/ui-02.cjs
```

类型检查和 ESLint 通过。Vitest 24 个文件、116 项通过。新增非法日期、草稿与图层去重、热量范围与目标、训练暂停优先级和跨页选日测试。生产构建成功，姿态资源同步四项。Vite 提示主 JS 分块约 2.27 MB，gzip 约 736 kB。三个浏览器脚本均通过。UI-00 和 UI-01 的截图输出至临时目录，保留原验收证据。UI-02 重跑会覆盖本目录同名图片。

### 本地服务专项

使用单独的 MySQL 8.0.36 进程，绑定 127.0.0.1:35964，三个临时库均迁移到 24，dirty 为 false。只用合成账号，已正常关闭临时 MySQL。各脚本由各自 Go 测试启动，使用独立 Gin 路由集和 Vite 开发服务器。不同专项没有注册的接口可能返回 404，不能视为完整部署测试。未连接真实外部服务。

| 专项 | 实测 |
| --- | --- |
| [daily-desktop.cjs](../../../frontend/scripts/daily-desktop.cjs) | TestDailyDesktop 通过。1440×960，合成登录，真实每日状态和 MySQL。首次读写故障、保留输入、跳过、暂停判断、改填、昨天、刷新、后退和两周对比通过。成功持久化 3 次 |
| [privacy-desktop.cjs](../../../frontend/scripts/privacy-desktop.cjs) | TestPrivacyMySQL 通过。1366×844、390×844，真实登录和授权事务。拒绝、同意、刷新、撤回、另一页旧修订 409、历史失败重试、手动入口、虚拟相机释放和拒绝均通过。JPEG 方向修正后 EXIF 为 0，识别与外部请求为 0 |
| [agents-desktop.cjs](../../../frontend/scripts/agents-desktop.cjs) | TestAgentsDesktop 通过。Go、Python、本地事实和 MySQL 联调，合成登录与内存检查点。档案读取重试、待调课、手帐保存与回读、未保存保护、四类资源追问、切换账号、八项建档和新账号无旧记录通过。令牌过期后断言没有重发，再主动重试 |

在 backend-go 复测。先启动独立回环 MySQL 并创建 lefit_phase15_test、phase22_blank、lefit_phase13_test 三个空库，预留 34942。沿用上面的浏览器环境变量。将下方 TEST_MYSQL_USER 设置为临时库专用连接身份，按实际认证方式提供连接信息，勿在日志输出。Python 使用 ai-service 已安装项目依赖的虚拟环境。

```powershell
$env:LEFIT_PHASE15_TEST_DSN = "$($env:TEST_MYSQL_USER)@tcp(127.0.0.1:35964)/lefit_phase15_test?parseTime=true&loc=Asia%2FShanghai"
$env:LEFIT_PHASE22_TEST_DSN = $env:LEFIT_PHASE15_TEST_DSN.Replace('lefit_phase15_test','phase22_blank')
$env:LEFIT_PHASE13_TEST_DSN = $env:LEFIT_PHASE15_TEST_DSN.Replace('phase15','phase13')
foreach ($dsn in $env:LEFIT_PHASE15_TEST_DSN,$env:LEFIT_PHASE22_TEST_DSN,$env:LEFIT_PHASE13_TEST_DSN) {
  $env:LEFIT_DATABASE_DSN = $dsn
  go run ./cmd/migrate up
}
$env:LEFIT_DAILY_DESKTOP = '1'
$env:LEFIT_PRIVACY_BROWSER = '1'
$env:LEFIT_AGENTS_PYTHON = (Resolve-Path ../ai-service/.venv/Scripts/python.exe).Path
go test ./internal/daily -run '^TestDailyDesktop$' -count=1 -v -timeout 150s
go test ./internal/auth -run '^TestPrivacyMySQL$' -count=1 -v -timeout 150s
go test ./internal/workout -run '^TestAgentsDesktop$' -count=1 -v -timeout 160s
```

## 改动、素材与恢复

[改前清单](before.txt) 198 项，[改后清单](after.txt) 204 项，按 SHA-256 和路径记录 frontend 源码、脚本、静态资源和顶层配置，排除 node_modules、dist 和 debug.log。修改 19 项、新增 6 项。另交付本目录的记录、两份清单和 24 张截图。

| 类别 | 文件，相对 frontend |
| --- | --- |
| 新增 | src/components/daily/ 下 home.ts、home.test.ts、useDayRead.ts，scripts/ui-02.cjs、scripts/fixtures/ 下 woods.jpg、meal.jpg |
| 首页与共享展示 | src/views/user/HomeView.vue、src/views/auth/GuestView.vue、src/components/ 下 JournalSummary.vue、FileImage.vue、daily/DailyCard.vue |
| 路由与授权衔接 | src/layouts/ 下 UserLayout.vue、UserNavigation.vue、UserNavigation.test.ts，src/views/user/CheckinView.vue |
| GET 请求取消 | src/api/ 下 checkin.ts、cycles.ts、daily.ts、files.ts、journal.ts、profile.ts、workout.ts。仅增加可选 AbortSignal，未改 URL、载荷或鉴权 |
| 回归脚本 | scripts/ 下 ui-00.cjs、ui-01.cjs、agents-desktop.cjs |

纸纹、手帐本、枝叶、哑铃为本地 CSS 或 SVG，沿用访客拼贴与 Element Plus 图标。测试账号的[树林](https://images.unsplash.com/photo-1441974231531-c6227db76b6e?w=900&q=85)和[餐盘](https://images.unsplash.com/photo-1490645935967-10de6ba17061?w=600&q=85)按 [Unsplash 许可](https://unsplash.com/license)存于浏览器测试目录，未引入产品构建。实际首页只从所选日手帐图层读取原图。

恢复时先保留当前工作副本，对清单核查后续修改。用阶段前备份还原上述 19 个既有文件，将 6 个新增文件移出前端，再跑四项前端检查。此机阶段前副本在 `%TEMP%\lefit-ui02-01a28ddf\src` 和同级 scripts，临时目录可能被系统清理。19 个既有文件的备份哈希与改前清单一致。无需回滚业务数据库或清空用户记录。

## 修正与未测边界

- 复拍前修正了手机日期热区不足、日期框焦点重叠和训练操作孤字换行。日期入口至少 140×44px。训练摘要使用实际可得的计划时长与动作数，进行中和暂停使用对应记录。手机保留往日入口、顶部 AI 助手和底部「我的」。
- 参考图中的真实头像、通知和训练人物没有对应首页数据，使用原账号首字与自绘器械图标。无可信手帐时间时省略时间。无照片时桌面显示纸本插画，手机直接展示文字。训练安排使用进入周历的箭头，恢复训练需要用户操作。
- 截图采用隔离接口和测试图片。专项未覆盖生产网络、真实 OSS、模型、真机相机、手机原生键盘与安全区、Safari 或 Firefox。浏览器可中止读取并丢弃迟到结果，无法撤销服务端已完成的操作。跨标签同步依赖现有 storage 事件。未做公网发布和负载测试。

