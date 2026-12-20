# UI-00 全局设计系统、响应式布局与公共导航

## 路由与实施顺序

改前用户区桌面与手机共用十个平铺链接和退出按钮，详情从业务页进入。按下表先整合公共导航，再接同日分区与授权，最后验证公共页面、用户及管理员边界。表中“用户”均需 USER 会话和已确认必要条款，另列例外。数据仍由对应页面的既有 API 提供。可用浏览器后退返回来源页。

| 路径 | 桌面入口 | 手机入口 | 数据与条件 | 返回 |
| --- | --- | --- | --- | --- |
| /legal/:doc?/:version? | 页脚、直接链接 | 同左 | 公开版本快照和 public/site，含 terms、privacy、sensitive、ai、safety 与 #contact | 返回 LeFit 或关闭新标签 |
| /login、/register | 受保护链接跳转、认证页互链 | 同左 | 访客，auth 和站点版本，注册保留三项确认 | 登录回原目标或角色首页，注册按原流程 |
| /、/home | 标志、今日 | 标志、底栏今日 | 按角色分流，用户需健康授权，daily-state、profile、cycles、workouts、journal | 今日或历史日期 |
| /workout/:id? | 训练 → 今日训练、训练记录 | 底栏训练 → 今日训练、记录 | 用户及健康，workouts | 今日训练或周历 |
| /cycles | 训练 → 训练周历 | 底栏训练 → 训练周历 | 用户及健康，cycles、training-plans | 今日 |
| /pose、/pose/session/:id、/pose/reports/:id | 训练 → 姿态教练、动作与报告 | 底栏训练，同左 | 用户及健康，pose，相机另询 | 姿态教练或原训练 |
| /equipment、/equipment/:id | 训练 → 器械库 → 详情 | 底栏训练，同左 | 用户，equipment、exercises，个性化替代需健康 | 筛选列表 |
| /checkin/:date? | 饮食、手帐 | 底栏饮食、手帐 | 用户，food 与 journal，手动可用；训练、照片、识别、润色分别按用途判断 | 同日分区、今日 |
| /checkin/confirm/:fileId | 饮食 → 上传 | 同左 | 用户及照片与识别，food/recognitions | 指定日期或打卡页 |
| /chat/:sessionId? | AI 助手、业务追问 | 顶部 AI 助手、业务追问 | 用户，chat，历史可读，发送需健康和 AI，图片另验 | 会话列表或追问来源 |
| /profile、/profile/edit | 头像 → 训练档案 → 编辑 | 我的 → 训练档案 → 编辑 | 用户及健康，profile | 档案、今日 |
| /privacy、/memories | 头像 → 隐私与安全、长期记忆 | 我的，同左 | privacy、rights、memories，待复核仍可管理既有数据，开启记忆需健康、AI 与记忆许可 | 今日或条款复核 |
| 退出登录 | 头像 | 我的 | auth/logout、清会话 | 登录 |
| /403、未匹配路径 | 越权或错误链接 | 同左 | 无业务请求 | 按角色返回首页，访客经登录 |
| /admin、/admin/users、/admin/pose-rules、/admin/knowledge、/admin/knowledge/:id | 原管理侧栏及详情 | 原管理布局 | 仅 ADMIN，admin 接口 | 列表或仪表盘 |
| /admin/equipment、其下 categories、new、:id/edit 及 /admin/exercises | 原管理器械入口及子页、动作路由 | 原管理布局 | 仅 ADMIN | 器械列表或仪表盘 |

## 验收结论与证据

2026-12-19 本机回环验收通过。范围限 UI-00。四张定稿均已逐张打开，对照手帐首页 V2 的页头、导航、间距和单端布局。下图来自本次构建的 Vue 应用，使用 Chromium 无头浏览器和隔离的 API 替身。移动端为触控模拟。没有连接生产数据，没有修改后端、部署、数据库或主线验收记录。

![桌面端今日实拍](home-1440.png)

![手机端今日实拍](home-390.png)

| 场景 | 1440×900 键盘 | 390×844 触控 | 360×800 触控 |
| --- | --- | --- | --- |
| 今日与双叶字标 | [1440px](home-1440.png) | [390px](home-390.png) | [360px](home-360.png) |
| 训练菜单 | [1440px](training-1440.png) | [390px](training-390.png) | [360px](training-360.png) |
| 账号菜单 | [1440px](account-1440.png) | [390px](account-390.png) | [360px](account-360.png) |
| 饮食定位 | [1440px](food-1440.png) | [390px](food-390.png) | [360px](food-360.png) |
| 手帐定位 | [1440px](journal-1440.png) | [390px](journal-390.png) | [360px](journal-360.png) |
| 页脚与备案链接 | [1440px](footer-1440.png) | [390px](footer-390.png) | [360px](footer-360.png) |
| 缺健康授权 | [1440px](permissions-1440.png) | [390px](permissions-390.png) | [360px](permissions-360.png) |
| 待复核 | [1440px](review-1440.png) | [390px](review-390.png) | [360px](review-360.png) |
| 管理端回归 | [1440px](admin-1440.png) | [390px](admin-390.png) | [360px](admin-360.png) |
| 首次检查的日期控件（修正前） | [1440px](before-date-1440.png) | [390px](before-date-390.png) | [360px](before-date-360.png) |

同一桌面上下文检查横向缩放，以下链接均为训练菜单打开时的真实视口。高度默认 900px。[767](menu-767.png)、[768](menu-768.png)、[769](menu-769.png)、[1023](menu-1023.png) 使用底栏，[1024](menu-1024.png)、[1025](menu-1025.png) 使用横向导航。另测 [844×390 横屏](menu-844.png)。菜单可滚动，Esc 关闭并回到原按钮。首次浏览器检查发现日期框截断、窄屏复核标题单字换行和菜单焦点贴边。复测时日期单列在前后一天之间，复核标题与焦点框均可见。

## 复测条件与结果

Windows，Node 24.15.0，npm 11.12.1，Playwright 1.62.1，Chromium 156.0.8078.4。前端依赖已安装，Playwright 从本地工具运行时加载。以下命令在 frontend 执行，若浏览器由 Playwright 自带可省略可执行文件路径。

```powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
node scripts/ui-00.cjs
```

- 类型检查、ESLint、构建通过。Vitest 23 个文件、92 项通过，包含原路由守卫 5 项。新增分区与分组路由、重复识别、无授权贴纸访问测试。构建同步 4 个既有姿态 WASM 文件。Vite 仍提示主 JS 包超过 500 kB，约 2.25 MB，gzip 约 728 kB。
- [浏览器脚本](../../../frontend/scripts/ui-00.cjs) 启动仅限 127.0.0.1 的 Vite preview，关闭项目开发代理，拦截 API 并阻断外部访问。以虚构 USER / ADMIN 会话、空档案、空记录和虚构站点资料复测。日期按上海时区动态取得，历史日使用单独测试日期。截图在输入草稿之前采集。浏览器脚本再次运行会覆盖同名实测图。
- 三个主视口最终各报告 0 个异常。无未捕获页面错误、意外控制台警告或错误、未匹配接口、意外业务写入、外部请求或所测页面整页横向溢出。未登录模拟返回预期的 auth/refresh 401，导航取消的 ERR_ABORTED 不计网络故障。早期测试替身漏填问卷可空字段，已对齐结构再跑。已修复导航模板格式化引起的构建错误和脚本导入的 lint 错误。

| 操作与预期 | 最终实测 |
| --- | --- |
| 进入今日，以 Enter 或点按训练菜单，分别到今日训练、周历、姿态、器械，再从我的到隐私、档案、记忆，从顶部到 AI。逐次回今日 | 三视口均能进入和返回。桌面另测 Space 展开、Tab 到首项、Esc 还焦。可见主导航目标宽高均至少 44px |
| 滚至今日页底，检查法律与帮助、运营者和备案链接，再测试缩放及输入 | 页脚末项在底栏上方。125% 根字号无整页横向溢出。启用减少动画偏好。手机模拟可视高度缩至 415px，手动录入弹层内最后一个输入框聚焦、滚动后中心可命中。Esc 可关闭弹层 |
| 今日进入饮食，滚回顶部再点饮食。直达带日期的手帐，输入未保存内容，切到饮食、后退、前进、拒绝换日 | 选中与定位一致，异步内容可用后滚动。切分区和历史前后移动没有额外 API 请求，日期与输入保留。取消换日后草稿仍在。旧 /checkin 无分区参数从页首打开 |
| 确认浏览器重载，分别刷新两个分区 | 定位和选中项恢复。按原保护确认离开后未保存内容清空，未新增本地持久化或自动保存 |
| 另一标签发出授权变更事件，撤回健康，模拟旧版本、照片未授权与识别不可用 | 今日退出受限内容，展示选择用途和手动路径。手帐与历史聊天仍可打开，没有训练摘要、档案、训练计划或识别越权请求。旧版本显示重试。双授权有效时直达确认页仍等待手动开始 |
| 旧账号打开今日，查看协议原文并 Esc 返回，经我的进入隐私 | 复核先显示，未提前请求每日状态或用途状态。未勾选不能继续，仍能访问权限管理且开启按钮禁用 |
| 退出、匿名直达受限页、进入注册和公开隐私文件，交叉访问角色页面和未知地址 | 退出回登录，受限地址保留 redirect。注册页原三项确认入口和公开文件可达。双向越权进入 403，未知页出现 404。管理员仪表盘及权利面板使用原布局，无用户主题容器 |

## 文件与设计决定

未发现适用的 AGENTS.md 或 Git 元数据。核对了项目 README、阶段 19 追溯、20 至 25 验收相关记录、前端入口、路由守卫、隐私 API 与 Go privacy/gate.go。[改前清单](before.txt) 174 项，[改后清单](after.txt) 177 项，覆盖 frontend/index.html、src、scripts 的 SHA-256，不含依赖目录、构建产物及验收图。新增 3 个前端文件，调整 30 个原文件。

| 位置（相对 frontend） | 文件和用途 |
| --- | --- |
| index.html、src | App.vue、assets/main.css、layouts/UserLayout.vue、新增 layouts/UserNavigation.vue、router/index.ts。设置安全区、用户主题、容器与导航，今日页脚移入用户布局，保留路由和角色守卫 |
| src/components/legal、src/views/error | ReviewTerms.vue、SiteFooter.vue、ForbiddenView.vue、NotFoundView.vue。复核、公开链接、错误页的窄屏排版 |
| src/views/user | HomeView.vue、EquipmentListView.vue、MemoryView.vue、WorkoutView.vue。主题、入口链接、窄屏换行和固定栏避让，保留主体 |
| src/components/daily、src/components/workout | DailyCard.vue、FactsPanel.vue、WorkoutSummary.vue。日期区、摘要栅格与字号间距 |
| src/views/user、src/components/checkin | CheckinView.vue、CheckinConfirmView.vue、EntryDialog.vue、JournalEditor.vue、JournalPhoto.vue、nutrition.ts。同日路由、表单宽度、授权与上传后的一次性操作 |
| src/views/user、src/components/chat | ChatView.vue、ResourceAsk.vue。按用途读取采纳状态，撤权时停止追问并拦截过期操作，不变更会话接口 |
| src 下测试 | 新增 layouts/UserNavigation.test.ts，更新 components/checkin/journal.test.ts、views/user/CheckinConfirmView.test.ts |
| scripts | 新增 ui-00.cjs，更新 privacy-desktop.cjs、rights-desktop.cjs、terms-desktop.cjs、safety-desktop.cjs 的菜单与识别操作。保留业务断言 |
| 项目 docs/ui-acceptance/00 | 本记录、清单和独立 PNG 实拍 |

- 暖米白 #FAFAF7、鼠尾草绿 #89A77B、深松绿 #25482D 用于用户主题，数字等宽。容器上限 1400px，部分业务页沿用局部阅读宽度。双叶标记和五个底栏图标为本地自绘 SVG。无通知入口，账号首字和用户名来自会话。手机按任务书保留顶部 AI 入口，账号移至我的。训练只预留 #111613、#B9ED76 与路由 meta.immersive 开关，本轮没有开启。
- 协议原文与追问弹层挂至 body，普通录入弹层在页面内。保留 Element Plus 层级和风险提示，窄屏限制弹层宽度。底部预留与导航共用尺寸和安全区。公开必要条款版本与分项授权告知版本各按原接口校验，注册确认不代替可选授权。
- 同日分区使用 ?section=food 和 ?section=journal。无参数沿用页首并默认选中手帐。确认上传后仅在本次用户布局中传递一次文件编号。登录回跳、刷新和历史返回不重放识别，需主动点“开始识别”。确认打卡、开练和授权均需用户操作。

## 范围、补测和恢复

- 原首页仍是每日概览。定稿的个人手帐首页主体、照片拼贴、访客预览、登录注册弹窗、深色训练执行均未实现。UI-01 待接入的公共入口包括访客首页、示例切换、访客导航、写手帐等受保护入口、弹窗开关和认证回跳。当前保留 /login、/register、公开法律文件与备案入口。
- 未实测真机软键盘、刘海屏物理安全区、Safari、真实账户、后端写入、OSS、相机或外部模型。界面回归不代表真实服务验收。未做所有详情页和业务写操作的跨端全量回归。
- UI-00 未点名旧专项脚本。上述四个受影响脚本均通过 node --check。当前进程未配置专项隔离库和 Go 测试账户，未运行这些依赖真实中间件的集成脚本。补测时先按[阶段 25](../../phase-25-acceptance.md)准备一次性 MySQL、Redis、各自 TEST_DSN 与 Playwright 环境。在 backend-go 依次按[20](../../phase-20-acceptance.md)、[22](../../phase-22-acceptance.md)、[23](../../phase-23-acceptance.md)开启对应 LEFIT_TERMS_BROWSER、LEFIT_PRIVACY_BROWSER、LEFIT_SAFETY_BROWSER，运行 go test ./internal/auth -run 对应的 TestTermsMySQL、TestPrivacyMySQL、TestSafetyMySQL，附 -count=1 -v。按[24](../../phase-24-acceptance.md)设置 LEFIT_PHASE24_LAB 与 LEFIT_RIGHTS_BROWSER 为 1，运行 go test ./internal/rights -run TestRightsLab -count=1 -v，仅使用可销毁的测试账户。
- 恢复时先备份当前文件。按前后清单找出差异，从本机历史或改前备份还原 30 个修改文件，移出新增导航、导航测试和浏览器脚本，核对改前哈希后重建前端。清单仅用于校验，不能单独还原源码。无需回滚数据库或服务端。
