# UI-08 跨端验收与修复

2026-12-20，Windows 本地隔离环境。仅用户前端、浏览器测试及本目录证据。按 [共同要求](../../ai-prompts/ui/README.md)、[UI-08](../../ai-prompts/ui/08-review.md)、[阶段 19 追溯](../../phase-19-traceability.md) 与 [阶段 25](../../phase-25-acceptance.md) 核对。没有改 API、后端、主线验收、部署或生产数据。以下结果不构成上线结论。

## 结果与边界

|类别|桌面|平板|手机|
|---|---|---|---|
|实测通过|前端四项、隔离 Go 专项、MySQL 8.0.36 及 Redis 7.4.2 相关流程|无实体设备|无实体设备|
|浏览器模拟通过|1366、1440、1920 双引擎核心布局，1440 全路由|768 竖、1024 横核心布局|360、390、430 竖与 844 横核心布局，360 全路由，390 旋转|
|仅替身通过|核心个人数据、训练快照、受控网络异常|两档个人数据与训练|同左，另有触控、换账号、缩高模拟键盘|
|失败|首轮旧定位及器械返回等待失败，最终专项通过|首轮 200% 字号重叠，已修复|首轮溢出及滚动断言失败，已复测|
|未测|生产模型、OSS、真实邮件、外部清理、管理全功能|实体平板和系统键盘|真机 iOS Safari、Android 浏览器、物理相机、安全区和输入法|

两引擎矩阵均无最终根宽超限、意外重定向或未处理页面异常。WebKit 对 interactive-widget 报不支持并忽略，保留 Chromium 的键盘适配，单列 viewportWarnings。预期匿名刷新 401、无效详情和未提供的管理数据 404 见矩阵；没有向外站发送业务请求。专项刻意触发 401、409、429、503 和断网。rights 隔离服务缺手帐与饮食汇总，周历隔离服务缺 rights，器械图请求被阻断，分别由对应专项验证，未按完整联通计。WebKit 只执行矩阵，业务交互主要由 Chromium 验证。缩高到 390/405 像素仅检查剩余空间。

## 缺口与复测

先核对公开示例和条款，再检查 USER 本人手帐及营养、健康与训练、AI 和记忆、数据权利，最后检查管理员分流。原有主题和权限门禁已存在。此前缺统一跨端证据、同一流程中的授权顺序及返回位置复测。对照 privacy/gate.go 与 UserLayout，身份和必要条款优先，照片与识别、健康与 AI、记忆分别判定。沿用上海日期和账号隔离，未更改授权、限流、写操作或撤回逻辑。

|复现与影响|修复和证据|
|---|---|
|根字号设 200%，360 宽访客页滚动宽 369，登录拆行挤压标志；1024 宽标志碰到今日标签|限制品牌字号及按钮内边距，导航按内容分列。复测根宽各为 360、1024，检查边界不交叠。[手机前](before-guest-360-200.png) · [后](guest-360-200.png) · [平板前](before-guest-1024-200.png) · [后](guest-1024-200.png)|
|访客热量目标被训练摘要的块级样式拆行|仅训练标题使用块级显示，热量和目标同一行。[前](before-guest-390.png) · [后](guest-390.png)|
|360 放大后手帐标题落单字、训练标题挤成竖排、kg 断行|调整标题与计时字号、单位最小列宽。放大仍需纵向滚动，教学区可独立滚动。[训练前](before-workout-360-200.png) · [后](workout-360-200.png) · [首页](home-360-200.png)|
|周历追问按钮被底栏部分遮住，自动点击先滚动，旧断言比较 431 和 778|公共按钮和链接预留滚动边距。脚本先居中并验证命中，再记录起点。日期未丢失，360 返回前后均 779，390 均 619，1440 均 187。[原起点](source.png) · [原返回](before.png) · [新起点](after-source.png) · [返回](360-back.png)|
|旧脚本仅查首组档案字段，条款夹具缺手帐读接口且同名相机入口有两个|按完整表单核对 8 字段，补齐只读空态并限定餐照相机。条款三组各 10 张验证，零外部尝试。器械首次未启动 Redis，补齐后通过。附加截图轮返回等待曾超时，增加骨架等待，保留小于 4 像素断言，复跑通过。[返回](training/return-390.png)|

定稿对照采用同一视口的一端。访客首例和登录均在顶部，原照片可辨、背景淡化，关闭可恢复示例与焦点。个人页保留真实编辑状态、日期和未确认提示；无头像用首字，窄屏顶栏保留 AI 入口。桌面左右分栏，手机照片在摘录下方。手帐图片沿用 UI-02 的 scripts/fixtures/woods.jpg 与 meal.jpg，仅拦截测试 URL。访客沿用 UI-01 本地示例。训练使用动作库步骤和既有 SVG，未用定稿人物或虚构视频，空重量次数保持待填。短横屏主操作可能需下滚。

## 截图矩阵

C 为 Chromium 156.0.8078.4，W 为 Playwright WebKit 26.5。点击字母打开对应浏览器实际截图。公开两列为浏览器模拟通过，个人和训练两列为仅替身通过。全部采用 CSS 像素，截图为首屏。两引擎各 102 个快照，包含 36 个常规核心场景、12 个放大场景和其余 27 条路由各两档。

|视口|访客|登录|个人首页|执行|
|---|---|---|---|---|
|1366×768|[C](guest-1366.png) [W](webkit/guest-1366.png)|[C](login-1366.png) [W](webkit/login-1366.png)|[C](home-1366.png) [W](webkit/home-1366.png)|[C](workout-1366.png) [W](webkit/workout-1366.png)|
|1440×900|[C](guest-1440.png) [W](webkit/guest-1440.png)|[C](login-1440.png) [W](webkit/login-1440.png)|[C](home-1440.png) [W](webkit/home-1440.png)|[C](workout-1440.png) [W](webkit/workout-1440.png)|
|1920×1080|[C](guest-1920.png) [W](webkit/guest-1920.png)|[C](login-1920.png) [W](webkit/login-1920.png)|[C](home-1920.png) [W](webkit/home-1920.png)|[C](workout-1920.png) [W](webkit/workout-1920.png)|
|768×1024|[C](guest-768.png) [W](webkit/guest-768.png)|[C](login-768.png) [W](webkit/login-768.png)|[C](home-768.png) [W](webkit/home-768.png)|[C](workout-768.png) [W](webkit/workout-768.png)|
|1024×768|[C](guest-1024.png) [W](webkit/guest-1024.png)|[C](login-1024.png) [W](webkit/login-1024.png)|[C](home-1024.png) [W](webkit/home-1024.png)|[C](workout-1024.png) [W](webkit/workout-1024.png)|
|360×800|[C](guest-360.png) [W](webkit/guest-360.png)|[C](login-360.png) [W](webkit/login-360.png)|[C](home-360.png) [W](webkit/home-360.png)|[C](workout-360.png) [W](webkit/workout-360.png)|
|390×844|[C](guest-390.png) [W](webkit/guest-390.png)|[C](login-390.png) [W](webkit/login-390.png)|[C](home-390.png) [W](webkit/home-390.png)|[C](workout-390.png) [W](webkit/workout-390.png)|
|430×932|[C](guest-430.png) [W](webkit/guest-430.png)|[C](login-430.png) [W](webkit/login-430.png)|[C](home-430.png) [W](webkit/home-430.png)|[C](workout-430.png) [W](webkit/workout-430.png)|
|844×390|[C](guest-844.png) [W](webkit/guest-844.png)|[C](login-844.png) [W](webkit/login-844.png)|[C](home-844.png) [W](webkit/home-844.png)|[C](workout-844.png) [W](webkit/workout-844.png)|

## 逐路由复测

由 [router/index.ts](../../../frontend/src/router/index.ts) 中 31 个具名记录生成。逐条直达并检查最终路径、根宽、页面异常和控制台。角色为脚本中合成会话。两列分别为 1440×900、360×800，均限浏览器模拟或替身。管理页只验共享布局，缺数据时不计功能通过。详情异常用 999，未匹配路径用 /missing，确认页只打开不提交，日期按上海当天，法务用 /legal/privacy。具体请求缺项、实际 URL、滚动尺寸、导航文本和兼容提示见 [Chromium 原始矩阵](routes.json) 与 [WebKit 原始矩阵](webkit/routes.json)。

|UI|路由|身份|直达预期|实测|桌面|窄屏|
|---|---|---|---|---|---|---|
|01| `/` |匿名|示例可见，无弹窗|路径及宽度通过|[C](guest-1440.png) [W](webkit/guest-1440.png)|[C](guest-360.png) [W](webkit/guest-360.png)|
|01| `/legal/:doc?/:version?` |匿名|隐私文档可读|路径及宽度通过|[C](legal-1440.png) [W](webkit/legal-1440.png)|[C](legal-360.png) [W](webkit/legal-360.png)|
|02| `/home` |USER|本人摘要与今日高亮|路径及宽度通过|[C](home-1440.png) [W](webkit/home-1440.png)|[C](home-360.png) [W](webkit/home-360.png)|
|07| `/privacy` |USER|分项选择|路径及宽度通过|[C](privacy-1440.png) [W](webkit/privacy-1440.png)|[C](privacy-360.png) [W](webkit/privacy-360.png)|
|07| `/memories` |USER|记忆管理|路径及宽度通过|[C](memories-1440.png) [W](webkit/memories-1440.png)|[C](memories-360.png) [W](webkit/memories-360.png)|
|06| `/cycles` |USER|训练周历|路径及宽度通过|[C](cycles-1440.png) [W](webkit/cycles-1440.png)|[C](cycles-360.png) [W](webkit/cycles-360.png)|
|04| `/workout/:id?` |USER|执行中隐藏公共栏|路径及宽度通过|[C](workout-1440.png) [W](webkit/workout-1440.png)|[C](workout-360.png) [W](webkit/workout-360.png)|
|05| `/chat/:sessionId?` |USER|会话入口|路径及宽度通过|[C](chat-1440.png) [W](webkit/chat-1440.png)|[C](chat-360.png) [W](webkit/chat-360.png)|
|03| `/checkin/:date?` |USER|当天编辑区|路径及宽度通过|[C](checkin-1440.png) [W](webkit/checkin-1440.png)|[C](checkin-360.png) [W](webkit/checkin-360.png)|
|03| `/checkin/confirm/:fileId` |USER|餐照确认，饮食高亮|路径及宽度通过|[C](checkin-confirm-1440.png) [W](webkit/checkin-confirm-1440.png)|[C](checkin-confirm-360.png) [W](webkit/checkin-confirm-360.png)|
|07| `/profile` |USER|训练档案|路径及宽度通过|[C](profile-1440.png) [W](webkit/profile-1440.png)|[C](profile-360.png) [W](webkit/profile-360.png)|
|07| `/profile/edit` |USER|编辑表单|路径及宽度通过|[C](profile-edit-1440.png) [W](webkit/profile-edit-1440.png)|[C](profile-edit-360.png) [W](webkit/profile-edit-360.png)|
|06| `/pose` |USER|姿态入口|路径及宽度通过|[C](pose-home-1440.png) [W](webkit/pose-home-1440.png)|[C](pose-home-360.png) [W](webkit/pose-home-360.png)|
|06| `/pose/session/:id` |USER|无效会话提示|404 留在原页|[C](pose-session-1440.png) [W](webkit/pose-session-1440.png)|[C](pose-session-360.png) [W](webkit/pose-session-360.png)|
|06| `/pose/reports/:id` |USER|无效报告提示|404 留在原页|[C](pose-report-1440.png) [W](webkit/pose-report-1440.png)|[C](pose-report-360.png) [W](webkit/pose-report-360.png)|
|06| `/equipment` |USER|筛选与空列表|路径及宽度通过|[C](equipment-list-1440.png) [W](webkit/equipment-list-1440.png)|[C](equipment-list-360.png) [W](webkit/equipment-list-360.png)|
|06| `/equipment/:id` |USER|器械不存在提示|404 留在原页|[C](equipment-detail-1440.png) [W](webkit/equipment-detail-1440.png)|[C](equipment-detail-360.png) [W](webkit/equipment-detail-360.png)|
|00| `/admin/` |ADMIN|管理布局|路径及宽度通过|[C](admin-dashboard-1440.png) [W](webkit/admin-dashboard-1440.png)|[C](admin-dashboard-360.png) [W](webkit/admin-dashboard-360.png)|
|00| `/admin/users` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-users-1440.png) [W](webkit/admin-users-1440.png)|[C](admin-users-360.png) [W](webkit/admin-users-360.png)|
|00| `/admin/exercises` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-exercises-1440.png) [W](webkit/admin-exercises-1440.png)|[C](admin-exercises-360.png) [W](webkit/admin-exercises-360.png)|
|00| `/admin/equipment` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-equipment-1440.png) [W](webkit/admin-equipment-1440.png)|[C](admin-equipment-360.png) [W](webkit/admin-equipment-360.png)|
|00| `/admin/knowledge` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-knowledge-1440.png) [W](webkit/admin-knowledge-1440.png)|[C](admin-knowledge-360.png) [W](webkit/admin-knowledge-360.png)|
|00| `/admin/pose-rules` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-pose-rules-1440.png) [W](webkit/admin-pose-rules-1440.png)|[C](admin-pose-rules-360.png) [W](webkit/admin-pose-rules-360.png)|
|00| `/admin/knowledge/:id` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-knowledge-detail-1440.png) [W](webkit/admin-knowledge-detail-1440.png)|[C](admin-knowledge-detail-360.png) [W](webkit/admin-knowledge-detail-360.png)|
|00| `/admin/equipment/categories` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-equipment-categories-1440.png) [W](webkit/admin-equipment-categories-1440.png)|[C](admin-equipment-categories-360.png) [W](webkit/admin-equipment-categories-360.png)|
|00| `/admin/equipment/new` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-equipment-new-1440.png) [W](webkit/admin-equipment-new-1440.png)|[C](admin-equipment-new-360.png) [W](webkit/admin-equipment-new-360.png)|
|00| `/admin/equipment/:id/edit` |ADMIN|管理布局|管理壳可达，数据 404|[C](admin-equipment-edit-1440.png) [W](webkit/admin-equipment-edit-1440.png)|[C](admin-equipment-edit-360.png) [W](webkit/admin-equipment-edit-360.png)|
|01| `/login` |匿名|登录框|路径及宽度通过|[C](login-1440.png) [W](webkit/login-1440.png)|[C](login-360.png) [W](webkit/login-360.png)|
|01| `/register` |匿名|注册框|路径及宽度通过|[C](register-1440.png) [W](webkit/register-1440.png)|[C](register-360.png) [W](webkit/register-360.png)|
|00| `/403` |匿名|拒绝访问|路径及宽度通过|[C](forbidden-1440.png) [W](webkit/forbidden-1440.png)|[C](forbidden-360.png) [W](webkit/forbidden-360.png)|
|00| `/:pathMatch(.*)*` |匿名|未知路径提示|路径及宽度通过|[C](not-found-1440.png) [W](webkit/not-found-1440.png)|[C](not-found-360.png) [W](webkit/not-found-360.png)|

## 前序交接与业务回归

下列各流程采用多套独立账号与夹具分段执行。接口替身只验证 UI 与请求约束，Go 专项检查对应持久化和授权。没有把分段结果算作同一个真实新用户的全链路。

|阶段与依据|操作、预期和实测|
|---|---|
|[00](../00/acceptance.md) 公共导航|ui-00 复跑桌面和两档手机，今日、训练、饮食、手帐、我的、AI、深链接与跨标签撤回通过。无会话跳登录，角色越权到 403，ADMIN 进入独立布局。|
|[01](../01/acceptance.md) 认证|ui-01 首访与刷新各仅一次 refresh 与 site，无弹窗。换示例、Tab 焦点、Esc、后退、减动效、错误密码→注册→原地登录→必要复核→当日编辑、退出和非法目标均通过。延迟手帐响应 900ms 后切第二账号、刷新、后退，DOM 无前账号标记。桌面另测合法深链、过期单弹窗、ADMIN、注册链接。terms、abuse 验证历史文档、版本、三项确认、冷却及重复发送。|
|[02](../02/acceptance.md) 首页|ui-02、daily、privacy 验证无健康权限仍可手写及手动录入，受限请求被拦截，慢响应、撤回、拒绝、重试与暂停建议通过。[新账号](flows/new-390.png) · [暂停建议](flows/safety-1440.png) · [撤回](flows/withdrawn-390.png)|
|[03](../03/acceptance.md) 手帐与饮食|ui-03 从无照片权限开始写文字，单开照片、上传、保存、换宽度及月历回看。生活照识别 0 次。手动保存 1 次，再单开识别，餐照失败重试、改至 150g、重新勾选、双击只确认 1 次。仅改正文至 v4，汇总不变，首页 330–370 kcal，再回手帐核对后才开健康。journal 专项复核更正、贴纸与日合计。[生活照](flows/photo-390.png) · [月历](flows/calendar-1440.png) · [手动](flows/manual-390.png) · [核对](flows/review-390.png) · [首页](flows/recheck-390.png)|
|[04](../04/acceptance.md) 执行|ui-04 健康门禁、计划和自由训练、暂停计时、恢复、刷新、失败核对、逐组完成与跳过、结束和放弃通过。结束后以脚本已完成记录回浅色首页，再进对应 77 号详情，无额外写入。pose 专项验证真实测试库训练完成及返回。[暂停](flows/paused-390.png) · [结束](flows/finished-1440.png) · [回首页](flows/done-390.png) · [待调课](flows/adjust-390.png) · [休息](flows/rest-390.png)|
|[05](../05/acceptance.md) AI|ui-05、agents、safety 验证流式重试与停止、来源编号、举报、风险说明、显式采纳、四种引用和返回。未接生产模型。[对话](flows/390-chat.png) · [来源](flows/390-sources.png) · [计划](flows/1440-plan.png)|
|[06](../06/acceptance.md) 周历与指导|catalog 检查肌群、无 AI 授权提示、替代和上下架；agents 验证授权后主动追问返回。cycle 调整与撤销，持久化写入 4 次。pose 验证相机拒绝与手动路径、暂停释放、报告修正和确认导入。ui-06 由这些脚本调用。[器械](training/equipment-390.png) · [周历](training/week-390.png) · [相机](training/camera-1440.png) · [报告](training/report-390.png)|
|[07](../07/acceptance.md) 个人与隐私|ui-07 覆盖档案、分项授权、记忆和权利工单；agents 换账号及档案录入，memory 核对来源、编辑、删除和清空验密，privacy 跨标签停用，rights 临时账号验证导出 34 区段、撤销、旧标签和注销边界。[记忆](flows/memory-390.png) · [权利](flows/rights-1440.png) · [工单](flows/tickets-390.png)|

## 命令及复测

frontend 已按锁文件安装。npm run typecheck、npm run lint、npm test、npm run build 均通过，Vitest 24 文件 123 项。Vite 仍提示大于 500 kB 的分块。设置 NODE_PATH 指向含 Playwright 的目录，LEFIT_CHROMIUM 指向本地无头 Chromium，WebKit 由 Playwright CLI install webkit 安装。先构建，再在 frontend 分别运行 node scripts/ui-08.cjs 和 node scripts/ui-08.cjs webkit。脚本只监听回环、使用 dist、阻断外站，指定账号来自请求拦截。ui-00、01、02、03、04、05、07 分别用 node 执行。本次将旧脚本输出重定向至临时目录，复测旧脚本请用独立工作副本以免更新历史截图。

按 [阶段 25](../../phase-25-acceptance.md) 准备一次性回环 MySQL 34964 和无持久化 Redis 34965 DB 1。仅使用空白测试实例，rights 固定使用这两个端口。10、12、13、15、17、20、21 使用 lefit_phaseNN_test，22、23、24 分别用 phase22_blank、phase23_upgrade、phase24_test。逐库设置 LEFIT_DATABASE_DSN 后在 backend-go 执行 go run ./cmd/migrate up 至 24 clean。LEFIT_PHASENN_TEST_DSN 对应各库，parseTime=true、loc=Local、charset=utf8mb4，默认库指向 13。LEFIT_AGENTS_PYTHON 指向 ai-service 的虚拟环境解释器，LEFIT_REDIS_URL 指向上述临时库。LEFIT_TERMS_SCREENSHOTS 和 LEFIT_UI06_DIR 指向新的证据目录。设置以下 LEFIT_ 后缀的开关为 1，释放 34942，串行运行。以下为最终通过用例的合并复测命令，实际有按包重跑。

~~~text
TERMS_BROWSER ABUSE_BROWSER PRIVACY_BROWSER SAFETY_BROWSER PHASE24_LAB RIGHTS_BROWSER
MEMORY_DESKTOP DAILY_DESKTOP CYCLE_DESKTOP POSE_DESKTOP CATALOG_DESKTOP JOURNAL_DESKTOP
go test -p 1 ./internal/daily ./internal/checkin ./internal/equipment ./internal/workout ./internal/memory ./internal/auth ./internal/rights -run 'Test(DailyDesktop|JournalDesktop|CatalogMySQL|CycleDesktop|PoseDesktop|AgentsDesktop|MemoryDesktop|TermsMySQL|AbuseMySQL|PrivacyMySQL|SafetyMySQL|RightsLab)$' -count=1 -v -timeout 360s
~~~

对应 frontend/scripts 中 terms、abuse、daily、journal、privacy、cycle、catalog、pose、agents、safety、memory、rights 的 -desktop.cjs 全部由 Go 测试启动。未单独连接日常服务。匿名、过期、权限撤回与错误码为主动注入或隔离服务负向用例。实体设备补测时以相同专用账号验证刘海安全区、系统键盘开合、横竖屏、触控返回和相机拒绝；真实服务需专用测试租户复验上传、识别、流式回复和清理。

## 文件与恢复

无 Git 元数据。见 [改前](before.sha256) 和 [改后](after.sha256) 的 frontend/src、scripts 清单。改动为 src/assets/main.css、layouts/UserNavigation.vue、components/JournalSummary.vue、components/workout/SetRow.vue、views/user/workout.css，以及 scripts 下 agents-desktop、catalog-desktop、terms-desktop、ui-01、ui-03、ui-04、ui-05 和新增 ui-08 的 .cjs 文件。本目录为新增证据。恢复时先保护后续编辑，按差异从本机临时备份 %TEMP%/lefit08qa 的 src 和 scripts 仅恢复上述既有文件，移出新增脚本并重新构建。临时目录可能被系统清理。已关闭专用数据库与缓存进程，无项目数据库回滚。
