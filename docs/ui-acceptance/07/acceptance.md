# UI-07 个人中心与隐私验收

2026-12-20，Windows 本地，Chromium 156.0.8078.4。仅交付 [UI-07](../../ai-prompts/ui/07-profile.md)。沿用 UI-00 的全局设计变量、公共导航、断点和安全区，UI-06 已交付周历、器械和姿态，保留原入口。没有进入 UI-08，未改后端、数据库结构、部署或主线记录，未发布。

## 范围和实施依据

已读[共同要求](../../ai-prompts/ui/README.md)，逐张打开访客、登录、手帐首页 V2 和训练 V1。核对项目 README、阶段 19 追溯、20–25 相关验收结论、[数据权利操作说明](../../phase-24-operations.md)、UI-00 至 06 交接，以及 UserLayout、ReviewTerms、auth、privacy API 和 Go gate、consent。未发现适用的 AGENTS.md 或 Git 元数据。[改前清单](before.txt)和[改后清单](after.txt)记录 frontend/src 和 scripts 的相对路径及 SHA-256。

1. 先检查「我的」与档案。USER 完成必要确认并有可用 health 后才读取档案、指标、伤病、训练计划、实际训练和姿态，饮食按上海日期读取。导航独立于档案，退出与永久注销分离。
2. 再检查隐私与记忆。GET /privacy 的 allowed 只表示是否开启，按 /privacy/history 倒序首条和告知版本区分未选、拒绝、撤回，服务不可用单列。按版本与 revision 提交单项选择，冲突重读。识别依赖照片，记忆写入依赖健康、AI、记忆及 /memories 的 enabled。保留撤回后的查阅、删除和清理进度。
3. 最后检查 /rights 及工单。个人与管理接口分离，管理员继续使用 /admin/rights。举报链接限定内容编号字符和长度，直达 #tickets，需主动填入和提交。注销仍由原生确认、验密、清会话、阻塞式回执提示和公开联系页接续，回执只在提示期间可见，关闭前需自行保存。未将回执写入 URL、截图或本记录。

## 浏览器实拍

各列为单独视口。来自生产构建、Playwright 真实渲染，使用本地合成账号和拦截接口。「我的」取自 ui-00 回归，其余来自 ui-07。手机为 Chromium 触控模拟。四张定稿没有独立个人页，按已登录首页的暖白、松绿、圆角、桌面顶栏和手机底栏延伸。未复制人物、照片或示例内容，未新增外部素材。以下截图不用于证明服务端写入。

| 场景 | 1440×900 | 390×844 | 360×800 |
| --- | --- | --- | --- |
| 我的入口 | [1440](account-1440.png) | [390](account-390.png) | [360](account-360.png) |
| 训练档案 | [1440](profile-1440.png) | [390](profile-390.png) | [360](profile-360.png) |
| 编辑档案 | [1440](edit-1440.png) | [390](edit-390.png) | [360](edit-360.png) |
| 分项授权 | [1440](privacy-1440.png) | [390](privacy-390.png) | [360](privacy-360.png) |
| 长期记忆 | [1440](memory-1440.png) | [390](memory-390.png) | [360](memory-360.png) |
| 数据管理 | [1440](rights-1440.png) | [390](rights-390.png) | [360](rights-360.png) |
| 投诉与申请 | [1440](tickets-1440.png) | [390](tickets-390.png) | [360](tickets-360.png) |

## 复测与结果

| 操作与预期 | 本次实测 |
| --- | --- |
| 从我的打开档案，改出生年份，取消时保留编辑，再保存 | 三端均出现离开提醒，放弃离开后数据可继续编辑，保存一次并返回档案。表单使用合成响应。保留指标、目标、伤病表单及原校验，本次未逐字段联调 |
| 另一标签撤回 health，未授权时仍能打开设置 | 合成状态配合真实 storage 事件使原档案卸载。无授权和待复核时捕获到的受限请求为 0。待复核能进入隐私及记忆，不能开启用途或新增记忆。ui-00 验证角色互访 403 和管理员布局 |
| 单独拒绝、开启、撤回，模拟漏收通知，再用旧修订提交 | TestPrivacyMySQL 及 privacy-desktop.cjs 在 1366、390 通过。旧修订实际返回 409 并提示核对。断开历史读取时显示失败，恢复后手动重试。照片单独开启不请求识别，虚拟相机释放、手动路径通过 |
| 记忆新增、纠正、重建、删除、撤回后回看、切换账号及返回 | TestMemoryDesktop 和 TestMemoryIsolationMySQL 通过。memory-desktop.cjs 使用合成登录和实际记忆处理器，注入读写中断后可恢复。另一账号不显示前账号记录。清空跳转 #clear 验密，不自动清空 |
| 取消注销、错密、冷却、导出下载与撤销 | ui-07 取消确认后请求数 0 且密码已清。注入 429 后倒计时，结束只恢复按钮，无自动重放。TestRightsLab 和 rights-desktop.cjs 在 1366、390 用临时账号实测错密 401，重新输入后下载本人完整 JSON，撤销后入口消失 |
| 工单、举报、注销与管理权限 | 合成深链接的说明初始为空，主动点击才填编号。TestSafetyMySQL 及 safety-desktop.cjs 验证真实消息来源链接与编号相符。TestRightsLab 验证管理员受理答复、刷新和前进后退、越权 403、复核和进度查询。专用账号注销弹出回执后跳转，旧标签退出且刷新无旧面板。后台复核测试不代表外部副本已清除 |

三种尺寸均检查滚动、按钮点击、键盘 Enter、触控菜单、锚点和横向溢出。工单页额外抽查 844×390 横屏、360×430 缩高和 125% 根字号，缩高下取消和提交可达。ui-07 无未预期控制台警告、错误、外部请求或页面异常。ui-00 三端均为 0 问题。专项服务初始无会话刷新 401、错密 401、冲突 409、模拟限流和中断均属预期。权利测试服务没有注册首页手帐日页、饮食汇总，出现两类 404，未计作首页联调成功。

首轮调整了导航测试预期、下拉框高度、工单锚点留白和提示停留时间。格式化曾使取消按钮的多行表达式编译失败，提取为 cancelAction 后重建并复跑。取证等待保存提示消失。导航回归曾写入 UI-00 截图目录，已用改写前备份恢复并逐文件比对哈希一致，最终重跑改用临时输出目录。

## 执行命令

frontend 已安装依赖，NODE_PATH 包含 playwright，LEFIT_CHROMIUM 指向本机 chrome-headless-shell.exe。分别运行以下命令，类型与 lint 通过、Vitest 24 文件 123 项通过、构建通过。Vite 仍提示大分块，主 JS 约 2287 kB，gzip 741 kB。最后单独复查 safety-desktop.cjs 的 ESLint 通过。

~~~powershell
npm run typecheck
npm run lint
npm test
npm run build
node scripts/ui-07.cjs
$env:LEFIT_UI00_SCREENSHOTS = (New-Item -ItemType Directory (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))).FullName
node scripts/ui-00.cjs
~~~

仅在全新回环实验环境复跑以下命令。专用 MySQL 8.0.36 端口 34964、无持久化 Redis 7.4.2 端口 34965、Vite 34942 空闲。本次测试实例已关闭。参照[阶段 25](../../phase-25-acceptance.md)建立 phase22_blank、lefit_phase17_test、phase24_test、phase23_upgrade 四个临时库，在 backend-go 逐库设置进程 LEFIT_DATABASE_DSN 后执行 go run ./cmd/migrate up，确认 24 clean。使用 parseTime=true 和 loc=Asia%2FShanghai。LEFIT_PHASE22_TEST_DSN、LEFIT_PHASE17_TEST_DSN、LEFIT_PHASE23_TEST_DSN 分别对应 22、17、23 专库。TestRightsLab 固定连接本机专库，会删除合成账号。保留浏览器环境变量，Go 启动本地服务并调用脚本。

~~~powershell
$env:LEFIT_PRIVACY_BROWSER="1"
$env:LEFIT_MEMORY_DESKTOP="1"
$env:LEFIT_PHASE24_LAB="1"
$env:LEFIT_RIGHTS_BROWSER="1"
go test -p 1 ./internal/auth ./internal/memory ./internal/rights -run 'TestPrivacyMySQL|TestMemoryDesktop|TestMemoryIsolationMySQL|TestRightsLab' -v -count=1 -timeout 240s
$env:LEFIT_SAFETY_BROWSER="1"
go test ./internal/auth -run TestSafetyMySQL -count=1 -v -timeout 240s
~~~

## 文件与恢复

- frontend/src/layouts 下的 UserNavigation.vue、UserNavigation.test.ts。
- frontend/src/views/user 下的 ProfileView.vue、ProfileEditView.vue、PrivacyView.vue、MemoryView.vue。
- frontend/src/components 下的 profile/ConditionSection.vue、legal/ContentOrigin.vue、legal/RightsPanel.vue。
- frontend/scripts 下的 consent.cjs、privacy-desktop.cjs、rights-desktop.cjs、safety-desktop.cjs、新增 ui-07.cjs。memory-desktop.cjs 未改。
- 本目录包含记录、两份清单及 21 张截图。恢复前先保存后续改动，按清单仅还原上述既有文件，本机临时备份在 %TEMP%\lefit-ui07-8833 的 src 与 scripts 中，临时目录可能被系统清理。移除本次新增脚本后重新构建。无需回滚数据库，恢复前端无法撤销已提交的数据操作。

未测真实手机输入法、Safari、真实摄像头、生产服务、模型、OSS、邮件和外部清理完成情况。缩高视口仅近似键盘占位。未用真实用户数据。
