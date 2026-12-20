# UI-01 · 访客首页与认证验收

2026-12-19，Windows 本机回环环境。**UI-01 在下列测试范围内通过。** 访客首次访问根路径可直接浏览两套本地示例，登录或注册时保留背景和阅读位置。已登录用户仍使用原个人首页或管理端。未实施 UI-02，未修改后端源码、项目数据库结构、部署配置或主线验收记录，未发布。

## 运行截图

来自本轮 Vue 构建和 Chromium 156.0.8078.4，由 [UI-01 浏览器脚本](../../../frontend/scripts/ui-01.cjs) 使用隔离接口替身采集。手机为 Chromium 触控模拟，截图时未输入凭据。各图为单个视口。

| 场景 | 电脑 1440×900 | 手机 390×844 | 手机 360×800 |
| --- | --- | --- | --- |
| 首次访问 | [访客首页](guest-1440.png) | [访客首页](guest-390.png) | [访客首页](guest-360.png) |
| 切换示例 | [晚霞手帐](evening-1440.png) | [晚霞手帐](evening-390.png) | [晚霞手帐](evening-360.png) |
| 登录 | [登录弹窗](login-1440.png) | [登录弹窗](login-390.png) | [登录弹窗](login-360.png) |
| 注册 | [注册弹窗](register-1440.png) | [注册弹窗](register-390.png) | [注册弹窗](register-360.png) |

![电脑端访客首页](guest-1440.png)

![手机端访客首页](guest-390.png)

## 范围、数据与顺序

已读[共同要求](../../ai-prompts/ui/README.md)、[任务书](../../ai-prompts/ui/01-guest-auth.md)、[UI-00 交接](../00/acceptance.md)、[项目说明](../../../README.md)、[阶段 19 追溯](../../phase-19-traceability.md)、[阶段 25 结论](../../phase-25-acceptance.md)及阶段 20–24 的相关验收记录。项目没有 Git 元数据，未找到适用的 AGENTS.md。逐张打开了访客预览、登录弹窗、手帐首页 V2 和训练 V1。前两张用于本轮对照，后两张用于核对共享视觉和阶段边界。

| 实施顺序 | 页面和数据 | 访问条件及操作 |
| --- | --- | --- |
| 1. 入口和导航 | `/`、公开站点配置、会话恢复 | 等待恢复后按身份分流。无会话只挂载公开预览，有效 USER 进入 `/home`，ADMIN 进入 `/admin`。沿用 UI-00 主题变量、双叶字标和桌面导航、手机底栏 |
| 2. 公开示例 | 访客手帐、训练和饮食卡 | 文案和数字独立编写。六幅场景由本轮 imagegen 原创生成，保存在 [本地图集](../../../frontend/src/assets/guest-photos.png)。拼贴、纸纹、枝叶和进度环由 CSS、SVG 绘制，操作图标用 Element Plus。展示组件通过参数与插槽接收内容，示例只在访客视图提供 |
| 3. 登录、注册和法律文件 | `/login`、`/register`、`/legal/:doc?/:version?` | 沿用 Pinia 认证、站点版本、ConfirmationFields、公开备案页脚和法律快照。注册三项分别确认，不授予健康、AI、照片、识别或记忆权限。直接打开法律文件跳过会话轮换 |
| 4. 回跳与会话结束 | 原受保护路由、ReviewTerms、UserLayout、AdminLayout | 原守卫核验角色，复核后按现有授权控制。对照了 [privacy.ts](../../../frontend/src/api/privacy.ts) 与 [Go 用途检查](../../../backend-go/internal/privacy/gate.go)。可管理已有隐私和记忆，手动记录仍可用。跳转不自动开练、上传、写入或授权 |

## 复测步骤和实测结果

### 浏览器隔离回归

测试站点配置、USER、ADMIN、空手帐和记录均为虚构数据。脚本从本机 Vite preview 加载 dist，关闭项目代理，拦截 API 并阻止外部访问。三个主视口均通过。未捕获页面异常、意外控制台警告或错误、未匹配接口、意外业务写入、外部请求和所测整页横向溢出均为 0。匿名刷新、错误密码、模拟令牌过期的 401、冷却 429、配置失败 503 属预设场景，另有真实专项验证版本冲突 409。导航取消产生的 ERR_ABORTED 不计为网络故障。

| 操作与预期 | 实测 |
| --- | --- |
| 无会话打开根路径，点「换个示例」，应保持清晰且不访问私人数据 | 三视口均无首访弹窗，页脚一份。时间、两行摘录、照片、训练和热量同步更新。浏览及打开、关闭表单期间仅有 `GET /api/v1/public/site` 和 `POST /api/v1/auth/refresh` 各一次，无个人接口请求 |
| 在第二套示例下滚后点「登录写手帐」，切换注册，阅读原文，连续两次 Esc | 第一次关闭阅读层并把焦点还给阅读按钮，第二次关闭认证层并还焦给写手帐。三视口恢复至原滚动位置 90px，晚霞示例保留。右上角关闭也回到根路径，无残留登录意图 |
| 依次点训练、饮食、桌面 AI 助手或手机「我的」，检查登录目标。登录页后退、前进，再切密码显隐 | 均在原预览上打开同一个弹窗，目标分别为训练、饮食分区、聊天或档案。后退关闭，前进重开。密码显隐、Tab、Shift+Tab、Enter 和 Esc 均可用 |
| 输入错误密码，再用需复核的用户登录写手帐 | 错误留在表单内。复核前仅发登录请求，确认后进入 `/checkin?section=journal`，按上海当日显示编辑区，检查元素在可视区内。未代填或提交手帐 |
| 桌面直达带查询和锚点的手帐地址，切换注册，注册后再次登录 | 注册后返回登录，密码为空，完整目标保留。登录后地址含原查询和 `#journal-editor`。两个表单分别模拟 429，来回切换保留剩余时间，倒计时结束没有自动提交 |
| USER 刷新、双标签退出、受保护请求失效、管理员分流 | USER 刷新仍在个人页。主动退出和收到 lefit-end 的另一标签均移除私人视图并回预览。模拟聊天请求令牌过期且刷新失败，预览上仅出现一次重新登录提示。ADMIN 登录携带用户目标时回管理端，访问根路径仍到管理端，退出回预览 |
| 配置故障、注册草稿、历史协议 | 配置失败禁用注册，重试成功后恢复选择。清除草稿会清空输入与勾选。匿名直达历史服务协议只请求站点配置。真实专项另测草稿刷新、原文与版本冲突 |
| 小屏、放大和横屏 | 390、360 使用触控，360 启用减少动画。三视口检查根字号 125% 及可视高度缩至 390px，弹窗可滚动，聚焦密码后关闭和提交可命中。另测宽 768、801、844、1024，高 390 的开关和横向溢出。公共导航回归另测 767–769、1023–1025 和 844×390 |

### 实际服务专项

在仅绑定 127.0.0.1 的临时 MySQL 8.0.36 和 Redis 7.4.2 实例运行项目 Go 测试服务。新建专用库，迁移至 24，使用脚本生成的合成账号，没有操作真实账号。认证专项使用实际 Gin、密码校验、会话 Cookie 和确认事务，其他业务依赖按原脚本部分替换。所用临时服务已关闭。

| 测试 | 实测结果 |
| --- | --- |
| [terms-desktop.cjs](../../../frontend/scripts/terms-desktop.cjs) · TestTermsMySQL | 通过。五类公开文件和历史版本、配置重试、备案链接白名单、原文关闭、刷新仅恢复用户名与邮箱、冲突后清空勾选并重新确认、拒绝退出、旧用户补齐三项及仅缺隐私项均通过。1366×900、390×844、683×600 各 10 项风险提示检查，外部尝试与页面错误为 0 |
| [abuse-desktop.cjs](../../../frontend/scripts/abuse-desktop.cjs) · TestAbuseMySQL | 通过。1366 和 390 宽度各验证注册 400 → 429 → 200、登录 401 → 429 → 200，重复点击、刷新冷却和主动重试符合预期。聊天和追问各一次模拟 429，未重复创建会话 |
| [rights-desktop.cjs](../../../frontend/scripts/rights-desktop.cjs) · TestRightsLab | 通过。仅对专项临时账号验密、下载、撤销、注销，1366 和 390 宽度下另一标签均回预览，刷新不恢复旧账号或自动弹窗。注销发起页仍保留回执提示及法律联系页路径。外部清理使用测试替身 |
| [ui-00.cjs](../../../frontend/scripts/ui-00.cjs) · 接口替身 | 最终构建三个视口均报告 0 个问题。回归菜单、同日饮食与手帐定位、未保存保护、分项授权、复核、页脚和管理员隔离。输出指向临时目录，保留旧验收截图 |

## 命令与复现环境

Node 24.15.0、npm 11.12.1、Playwright 1.62.1。前端已安装锁定依赖。在 `frontend` 运行下列命令。Playwright 使用本机工具运行时，其他环境可改成安装位置，使用默认浏览器时可省略 LEFIT_CHROMIUM。

```powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
$env:LEFIT_UI00_SCREENSHOTS = Join-Path $env:TEMP 'lefit-ui00-regression'
New-Item -ItemType Directory -Force $env:LEFIT_UI00_SCREENSHOTS | Out-Null
node scripts/ui-00.cjs
node scripts/ui-01.cjs
```

类型检查和 ESLint 通过，Vitest **23 个文件、111 项通过**，含 20 项守卫和回跳校验、9 项会话相关测试。覆盖非法日期、外站、循环、未知和越权目标，取消后迟到登录、旧刷新失败及聊天 POST 不自动重发。构建通过，按既有流程同步 4 个姿态资源。UI-01 脚本重跑会更新本目录同名截图。

实际服务专项在 `backend-go` 运行。只可使用空的隔离实例和专用临时账号。最终复测沿用本轮独立回环端口 34964、34965，Vite 需要空闲的 34942。TestRightsLab 固定使用上述端口和 phase24_test，会写入、删除合成记录。按[阶段 25 复测说明](../../phase-25-acceptance.md)建立 lefit_phase20_test、lefit_phase21_test 和 phase24_test，逐库将 LEFIT_DATABASE_DSN 指向相应测试库并运行 `go run ./cmd/migrate up`。设置 LEFIT_PHASE20_TEST_DSN 和 LEFIT_PHASE21_TEST_DSN 分别指向前两库，启用 parseTime 与 Asia%2FShanghai，保留上面的浏览器环境变量。

```powershell
$env:LEFIT_REDIS_URL = 'redis://127.0.0.1:34965/1'
$env:LEFIT_TERMS_SCREENSHOTS = Join-Path $env:TEMP 'lefit-ui01-terms'
$env:LEFIT_TERMS_BROWSER = '1'
$env:LEFIT_ABUSE_BROWSER = '1'
go test ./internal/auth -run 'TestTermsMySQL|TestAbuseMySQL' -count=1 -v -timeout 180s
$env:LEFIT_PHASE24_LAB = '1'
$env:LEFIT_RIGHTS_BROWSER = '1'
$env:LEFIT_RIGHTS_RESTORE = '0'
go test ./internal/rights -run TestRightsLab -count=1 -v -timeout 150s
```

## 文件和恢复

[改前清单](before.txt) 189 项，[改后清单](after.txt) 198 项。范围为 frontend 源文件、配置、脚本和公共资源，排除依赖、dist 与 debug.log。共新增 9 项，修改 21 项。清单以外的交付为本记录和同目录 12 张截图。

| 类别 | 文件，相对 frontend |
| --- | --- |
| 新增展示与素材 | src/assets/guest-photos.png、src/components/JournalSummary.vue、src/layouts/LeFitLogo.vue、src/views/auth/ 下 GuestView.vue、PreviewJournal.vue、AuthDialog.vue、PasswordField.vue |
| 新增浏览器测试 | scripts/ui-01.cjs、scripts/ui-fixtures.cjs |
| 入口、导航与表单 | src/App.vue、src/main.ts、src/assets/main.css、src/layouts/ 下 UserNavigation.vue、UserLayout.vue、AdminLayout.vue、src/views/auth/ 下 LoginView.vue、RegisterView.vue |
| 路由与会话 | src/router/index.ts、src/router/guards.ts、src/api/auth.ts、src/api/http.ts、src/stores/auth.ts、src/composables/useCooldown.ts、src/composables/useChatStream.ts |
| 修改测试 | src/router/guards.test.ts、src/stores/auth.test.ts、scripts/ 下 ui-00.cjs、terms-desktop.cjs、abuse-desktop.cjs、rights-desktop.cjs |

恢复时先保留当前工作副本，逐项核对后续修改。用阶段前备份恢复上述 21 个既有文件，移出 9 个新增文件，重新执行前端四项命令。本机临时恢复副本位于 `%TEMP%\lefit-ui01-01a28d81\ui01-original`，按 frontend 相对目录保存。其中 router/index.ts 已按首次读取的旧路由还原，其他 20 项来自修改前复制。临时目录可能被系统清理。无需回退业务库或清空用户数据。

## 修复与剩余差异

- 对照实拍修正了手机小照片与写手帐按钮相接、营养圆环选择器误旋转箭头、360 宽注册页底部返回链接截断。原脚本中退出后等待登录页的断言已改为检查预览和弹窗关闭。修正了双登录入口的定位歧义与浏览器替身中遗漏的公开站点、当日手帐响应。
- 实际采用 420px 登录卡片、手机两侧 16px、约 40% 暖白遮罩和 2.4px 模糊。为保留背景照片轮廓，模糊低于建议值。纸张、枝叶、字形和独立示例与定稿有差异。注册保留协议原文、风险提示和草稿说明，短屏可在弹窗内滚动。
- 会话续期后仅允许符合条件的 GET 重试，写入和流式消息须由用户重新提交。取消请求能阻止前端继续回写，无法撤销服务器已完成的操作。会话失效与跨标签行为已实测，未强制触发各浏览器的原生页面缓存恢复。
- 手机为浏览器模拟，未测真机软键盘、刘海安全区、Safari、Firefox、生产网络或真实外部供应商。Vite 仍提示主 JS 大分块，约 2.26 MB，gzip 约 733 kB。访客本地 PNG 图集约 2.78 MB，未测弱网首屏时间。
