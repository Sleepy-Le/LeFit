# UI-05 · AI 智能助手验收

2026-12-19，Windows 本地。仅交付 [UI-05](../../ai-prompts/ui/05-chat.md)。已核对共同要求、四张定稿、项目说明、阶段 19 追溯、20–25 验收、SSE 约定和 UI-00 至 UI-04 交接。当前目录无 Git 元数据，未发现适用的 AGENTS.md。未修改后端、项目数据库结构、部署、主线记录或 UI-06 页面，未发布。

## 实际运行截图

Vite 生产构建、Playwright Chromium 156.0.8078.4。下表为受控接口与虚构记录的实际网页截图。手机为触控视口模拟。四图里没有聊天专稿，沿用 home-v2 的浅色背景、绿系、导航和圆角，手机列表移至左抽屉，风险文字、来源、反馈号保留。访客与认证图只用于核对品牌和弹窗，训练深色仍限执行页面。没有新增外部素材或将定稿用作网页背景。

| 场景 | 1440×900 | 390×844 | 360×800 |
| --- | --- | --- | --- |
| 会话、输入、待核对、风险与举报 | [查看](1440-chat.png) | [查看](390-chat.png) | [查看](360-chat.png) |
| 手机会话抽屉 | 常驻左栏 | [查看](390-drawer.png) | [查看](360-drawer.png) |
| 仅公共来源 | [查看](1440-sources.png) | [查看](390-sources.png) | [查看](360-sources.png) |
| 计划预览 | [查看](1440-plan.png) | [查看](390-plan.png) | [查看](360-plan.png) |
| 确认采纳 | [查看](1440-confirm.png) | [查看](390-confirm.png) | [查看](360-confirm.png) |
| 未授权的历史阅读 | [查看](1440-denied.png) | [查看](390-denied.png) | [查看](360-denied.png) |
| 无会话 | [查看](1440-empty.png) | [查看](390-empty.png) | [查看](360-empty.png) |
| 长表格、代码和网址 | [查看](1440-long.png) | [查看](390-long.png) | [查看](360-long.png) |
| 原地追问 | [查看](1440-ask.png) | [查看](390-ask.png) | [查看](360-ask.png) |

## 范围与实施顺序

1. 复用 UI-00 的全局变量、UserLayout、UserNavigation、USER 路由、必要条款与隐私状态刷新。UI-04 已完成深色执行和暂停，本次只回归其导航及计划来源。先改 /chat/:sessionId? 的列表和阅读区，再处理输入、原地追问、SSE 和卡片。
2. 聊天历史通过会话和消息 GET 读取。额外使用后端已有的单会话 GET 找回列表外或归档深链接。对照 gate.go，DELETE 不依赖生成授权，POST、PATCH 需要 health 和 ai。未授权仍可阅读、删除和前往隐私页。图片发送另验 photo 和 vision，历史照片预览检查 photo。计划状态和采纳要求 health。没有修改授权文案、默认授权或自动补发。
3. 原地追问沿用 journal、pose、cycle、equipment 上下文。保留审核后的 result、来源和证据，忽略 delta 正文。仅 completed 可渲染结构化操作，待澄清结果不提供采纳编号，显式确认后才请求采纳。无终止事件按断线处理，重新加载只读取历史。429 恢复输入，手动重试复用原消息编号。切换和撤回会停止流，并隔离旧请求。
4. 首轮截图发现窄屏日期断开、浮动返回按钮遮住计划，已改为日期整体换行和标题栏按钮。处理重复断线提示，确认框改用松绿。扩展表格夹具到八列后验证桌面也可局部滚动。复测时等临时成功提示消失才拍后续场景。

## 文件清单

改前 frontend/src 与 frontend/scripts 共 194 个文件，改后 195 个。按 SHA-256 对照，以下 15 个原文件改动，新增 scripts/ui-05.cjs。下列路径相对 frontend。另新增本记录与上表 26 张 PNG。

- src/views/user/ChatView.vue，src/api/chat.ts、chatStream.ts、chatStream.test.ts，src/composables/useChatStream.ts
- src/components/chat 下的 ChatComposer.vue、ConversationList.vue、MessageList.vue、MessageBubble.vue、EvidencePanel.vue、SourceList.vue、MarkdownContent.vue、MarkdownContent.test.ts、ResourceAsk.vue、TrainingPlanCard.vue

## 命令与结果

在 frontend 使用现有锁文件依赖和 Node 24.15.0。可按本机安装位置调整浏览器路径。

```powershell
npm run typecheck
npm run lint
npm test
npm run build
$env:NODE_PATH = "$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/node_modules"
$env:LEFIT_CHROMIUM = (Get-ChildItem "$HOME/AppData/Local/ms-playwright/chromium_headless_shell-1248" -Filter "*headless*.exe" -Recurse | Select-Object -First 1).FullName
node scripts/ui-05.cjs
$env:LEFIT_UI00_SCREENSHOTS = (New-Item -ItemType Directory -Path "$env:TEMP/ui05-nav-$PID" -Force).FullName
node scripts/ui-00.cjs
```

类型、ESLint、构建通过。Vitest 24 文件 121 项通过，包含 SSE、Markdown 清理和证据面板。Vite 提示部分压缩后分块超过 500 kB，未在本阶段变更打包策略。UI-00 三视口各 0 问题，检查用户与管理员导航隔离，截图另存临时目录。

### 受控浏览器复测

UI-05 脚本在回环地址启动无代理 preview，拦截 API，拦截站外访问。三视口均通过。无意外接口、页面异常或未预期的控制台警告与错误。主动模拟 429、中止及无 done 的事件流。360 开启减少动画偏好。

| 操作 | 预期与实测 |
| --- | --- |
| 进入聊天、输入中文、模拟组合回车、触控开抽屉、Escape 关闭、加载更早记录 | 组合回车发送 0 次。可操作列表和阅读区，早期记录可见，加载时保留原消息。 |
| 归档、打开归档、刷新深链接、取消归档、切换会话 | 归档会话发送禁用，刷新仍定位原会话。空列表双击新建只发一次。 |
| 查看待核对与仅来源消息、打开计划、确认 | 个人记录与公共引用分开。确认前采纳请求 0 次，确认后 1 次。断线计划没有采纳卡，未展示测试 delta。 |
| 发送后停止，再次发送并向上阅读，返回底部 | 出现已停止。延迟回复完成没有抢走阅读位置，按钮可回到底部。 |
| 触发 429、等冷却结束、手动重试、断线后重新加载 | 内容恢复且没有自动重发，同一重试编号一致。撤回授权的模拟 storage 事件阻止迟到结果，仍可确认删除。 |
| 打开周历、选择日期并填写改期输入、修改追问、Ctrl+Enter、冷却后重试、停止、返回 | 同轮追问仅建一次会话，重试编号不变。返回时改期字段与页面滚动坐标保持。 |
| 横屏、缩短视口至 460 高、125% 根字号、长内容 | 所测页面没有整页横向溢出，输入框可见。表格、代码、不可点击网址在消息内滚动。 |

### 隔离服务复测

另用临时 MySQL 8.0.36（127.0.0.1 端口 35405），分别向全新 lefit_phase13_test、phase23_upgrade、lefit_phase21_test 顺序导入 backend-go/migrations 下 000001–000024 的 up 脚本。使用隔离 Redis 7.4.2 回环端口 36405 DB 1，关闭持久化。仅使用测试创建的虚构账户。保留 NODE_PATH 和 LEFIT_CHROMIUM，在 backend-go 串行执行两条 go test。安全与防滥用脚本都固定使用 34942，复测中同时启动曾导致防滥用轮挂起，分开运行，最后一轮 Redis 使用 36406。LEFIT_PHASE13_TEST_DSN、LEFIT_PHASE23_TEST_DSN、LEFIT_PHASE21_TEST_DSN 分别指向上述库，启用 parseTime=true 与 charset=utf8mb4，LEFIT_DATABASE_DSN 指向前者。勿使用日常或生产数据。

```powershell
$env:LEFIT_AGENTS_PYTHON = (Resolve-Path ../ai-service/.venv/Scripts/python.exe).Path
$env:LEFIT_SAFETY_BROWSER = "1"
$env:LEFIT_ABUSE_BROWSER = "1"
$env:LEFIT_REDIS_URL = "redis://127.0.0.1:36406/1"
go test ./internal/workout ./internal/auth -run 'TestAgentsDesktop|TestSafetyMySQL' -count=1 -v -timeout 180s
go test ./internal/auth -run TestAbuseMySQL -count=1 -v -timeout 180s
```

- agents-desktop.cjs 通过。真实 Go、隔离 MySQL、本地 Python 测试链路验证历史失败重载、键盘发送、四类追问、报告链接、差异与返回、账号切换和草稿保留。
- safety-desktop.cjs 在 1366 和 390 宽通过。验证 SSE 终止、未审核标记未进入 DOM、历史、复制标识、反馈入口和卡片。手写正文不追加 AI 标识。姿态和视觉使用替身。
- abuse-desktop.cjs 在 1366 和 390 宽通过。注册登录走隔离服务，聊天和追问 429 由脚本注入。每个宽度聊天和追问各一次请求，追问建会话一次，站外请求与页面异常均为零。

## 边界与恢复

未连接真实模型、OSS、邮件、生产网络或真机。受控事件验证交互和审核边界，不能证明真实模型质量、上传成功或举报送达。缩短视口仅模拟键盘占用，未测系统输入法候选窗、刘海屏和实体设备旋转。未做全站放大回归。会话列表沿用原有每页 100 条限制，超出首屏列表的已有链接可单独读取。

测试结束关闭隔离服务，测试数据不并入项目。恢复代码需从改前工作区备份还原上述 15 个文件、移除新增脚本并重新构建，验收资料可单独归档。无业务库迁移或授权回滚。停止生成不会撤销已保存的消息，重新加载前不要重复提交。
