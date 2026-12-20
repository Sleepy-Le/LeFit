# LeFit 阶段 11 验收记录 · 一日一页手帐与可编辑文案

2026-12-15，Windows 桌面。执行 [11-journal.md](ai-prompts/11-journal.md)，基于 [阶段 10](phase-10-acceptance.md) 及当前源码。本轮只交付阶段 11。根目录没有 Git，使用 SHA-256 和文件清单比对。未向日常开发库或生产库写入，未部署。

**结论**　隔离 MySQL、Go 接口、Python 路由、Vue 自动化和 Chromium 离线联调通过。两条 120–140 kcal 的饮食记录与两张生活照、一段文字混排后，刷新仍是五层，摄入仍为 **240–280 kcal**。外部模型、真实 OSS 和设备不在本次通过范围。

## 桌面操作

1. 登录普通用户，打开「饮食打卡与手帐」或 /checkin，默认上海今天。点日期、前一天、后一天、今天或左右月箭头翻页。左侧月历显示封面、心情或文字标识，下方显示截至所选日的七天热量区间，虚线区分缺失。右栏保留当日营养、目标和宏量区间。
2. 顶部「记饮食」保留手动录入和拍照识别。下方「饮食打卡」可更正、删除、看原图、按餐保存旧排版。右栏「记生活」可直接拍照、选图、写正文或选心情，无需选餐或食物识别。生活照走原有私图上传链路。首次保存前的预览、未保存编辑和撤销记录位于当前标签页内存。
3. 点「＋ 文字」添加文字层。点画布元素或从画布下方选择图层，用鼠标拖动或方向键移动，调整缩放、旋转、置顶、置底、像素、抠图或原图。生成中显示原图，每 2 秒查一次任务。失败可重试，切换风格和离页停止旧轮询。Delete 或「移出画布」只改日页。可撤销、重做、自动排版。已保存日页新增或移出的餐照可用「添加×餐照片」放回。
4. 本地模板随首次有效内容生成。点「重新生成」切换模板。正文与草稿独立。可选「AI 润色」只读取已确认饮食条数、已保存的生活照层数和自愿另填的短句。不会自动发送正文、原草稿、心情、图片或文件 ID。润色成功仅更新草稿，可撤销，仍须点「保存手帐」。纯文字日如需 AI，需主动提供短句。
5. 看到「已保存 · v…」后刷新核对。冲突时保留本地输入，先复制需要保留的文字，再点「重新加载」并确认。普通网络错误可重试。没有自动合并。训练摘要仅保留空插槽，未接入其他阶段功能。

## 文件清单

路径相对于根目录，构建产物、临时浏览器夹具、隔离实例与工具缓存未纳入源码。

| 目录 | 新增 | 修改 |
|---|---|---|
| backend-go/migrations/ | 000014_journal.up.sql、000014_journal.down.sql | 无 |
| backend-go/internal/journal/ | routes.go、page.go、polish.go、journal_test.go | 无 |
| backend-go/ | internal/ai/journal.go | cmd/api/main.go、internal/common/apperr/apperr.go、internal/checkin/repository/repository.go、internal/file/repository/repository.go |
| ai-service/ | app/api/routes_journal.py、app/prompts/journal.md、tests/test_journal.py | app/main.py |
| frontend/src/components/checkin/ | JournalEditor.vue、JournalCalendar.vue、JournalPhoto.vue、journal.ts、journal.test.ts | PhotoPicker.vue |
| frontend/src/ | api/journal.ts | views/user/CheckinView.vue、layouts/UserLayout.vue、components/FileImage.vue、types/files.ts |
| 项目文档 | docs/phase-11-acceptance.md | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md |

## 数据库与回退

仅增加 MySQL 迁移 000014。000001–000013、PostgreSQL、Redis 模式未改。日页和图层整页事务保存，原图及其派生文件纳入文件删除和孤儿清理检查，贴纸沿用 files 的原图、变体、风格和 style_version 唯一键。

| 表 | 行为 |
|---|---|
| journal_pages | (user_id, journal_date) 唯一。版本 0 创建，持久化从 1 开始。更新按本人、日期及版本做条件写，每次成功递增 |
| journal_layers | (page_id, layer_id) 主键。文字层只存内容，图片层关联本人已就绪的 food_image 原图。餐照还须匹配本人同日打卡原图。删除打卡级联图层，跨日更正在原事务清除旧关联。读取和月历再次检查归属、状态和日期 |
| journal_polishes | (user_id, journal_date, digest) 主键。摘要为模型输入的 SHA-256，不受纯排版变化影响。发请求前占位，成功缓存结果，进行中或失败保持 NULL。同一输入不自动再调用，避免超时后的重复费用 |

**实际迁移**　在独立回环 MySQL 8.0.36 中，lefit_phase10_test 从空库运行 `go run ./cmd/migrate up` 到 14。journal_upgrade 空库 up 后用 `go run ./cmd/migrate down 1` 回到 13，插入旧照片打卡与明细。再执行 up → down 1 → up，版本 14 → 13 → 14，全程 dirty=false。三次联查 original_file_id=1、120–140 kcal、x=0.32、y=0.44 均一致。该回退测试在没有新手帐的升级库完成。

**恢复步骤**　停写并暂停文件清理，备份完整库和对应私有对象，在副本核对三张新表行数。down 1 会移除图层、日页和润色去重数据。三表均空时可在 backend-go 使用上述回退命令，配套切回旧应用并用 `go run ./cmd/migrate version` 确认 13。已有日页时保留 14 全量快照及原库，另建隔离库从升级前快照恢复旧应用核对。旧清理器看不到日页引用，不能对共享对象运行。需要恢复使用时恢复版本 14 全量备份与匹配对象，核对版本、行数、封面及抽样日页后再开放写入。未在有真实内容的库做破坏性回退。

## API

沿用公开鉴权、请求 ID、code / error_key / message / data 封装。身份只取认证上下文，管理员无特殊读取通道。以下路径相对 `/api/v1/food`，日期 YYYY-MM-DD 为上海自然日，月份 YYYY-MM。

| 方法与路径 | 请求与 data |
|---|---|
| GET /journal?month=2026-11 | items 数组，每项 date、mood、可空 cover_file_id。只含已存日页，桌面与既有 GET /calendar 合并 |
| GET /journal/2026-11-30 | page 和 sources。无日页时 page.version=0，layers 为空。sources 为当天可用原图和贴纸的 id、style。Vue 合并 GET /checkins，按单餐贴纸分组，在各餐分区内保留相对坐标、缩放、旋转与前后关系。GET 不创建日页 |
| PUT /journal/2026-11-30 | 提交完整日页，成功返回 {"version":1}。并发首次创建或更新版本过旧返回 409 JOURNAL_CONFLICT，业务码 2047 |
| POST /journal/2026-11-30/polish | 例如 {"version":1,"note":"窗边的小花开了"}。返回 {"draft":"…","reused":false}。重复请求 reused=true。空 draft 表示本次无候选，保留可编辑内容 |
| POST /stickers、GET /stickers/:id、POST /stickers/:id/retry | 沿用原接口，创建或查询示例 {"original_file_id":19,"sticker_style":"cutout"}。pending、ready、failed。客户端按需调用既有文件 URL 接口，签名失效先重取一次 |
| POST /internal/v1/journal/polish（完整内部路径） | 只允许 Go 发起，带 X-Internal-Key 和 X-Request-ID。请求 {"food_records":2,"photos":2,"note":""}。拒绝额外字段、无事实且无短句、空输出、超限、部分医疗措辞和输入外数字。Python 超时 10 秒，Go 上限 12 秒，供应商 SDK 禁用重试 |

日页 PUT 请求体示例。ID 必须替换为当前用户实际资源。纯文字日可使用空 layers。

```json
{
  "version": 0,
  "theme": "linen",
  "mood": "平静",
  "body": "今天想把这些照片放在一起。",
  "draft": "今天记下了两张照片。",
  "layers": [
    {"id":"meal-8-14","checkin_id":8,"file_id":11,"style":"pixel","content":"","x":0.25,"y":0.28,"scale":1,"rotation":0,"z_index":0},
    {"id":"life-a","checkin_id":null,"file_id":19,"style":"cutout","content":"","x":0.65,"y":0.52,"scale":1.05,"rotation":5,"z_index":1},
    {"id":"text-a","checkin_id":null,"file_id":null,"style":"","content":"留住今天","x":0.5,"y":0.78,"scale":1,"rotation":0,"z_index":2}
  ]
}
```

正文最多 5000 字，草稿和单层文字各 300 字，润色短句 200 字，模型返回上限 120 字。theme 取 linen、mint、sky。mood 可空或开心、平静、期待、疲惫、低落。每页最多 100 层，稳定 id 由 1–64 位英文字母、数字、下划线或短横线组成，页内唯一。x/y 为中心归一化坐标 0–1，scale 大于 0 且不超过 10，rotation 为 −360 至 360 度，z_index 为 0–1000 整数。图片 style 取 pixel、cutout、original。无效输入返回 400 AUTH_INVALID_INPUT，缺身份返回 401，文件及源打卡归属或日期不符返回 404 FILE_NOT_FOUND 或 FOOD_CHECKIN_NOT_FOUND。

## 本轮命令与结果

修改前在各目录分别运行 Go `go test ./internal/checkin/... ./internal/file/... -count=1`、Python `uv run python -m pytest tests/test_vision_routes.py -q`、前端 `npm.cmd run test`。Go 相关包通过，Python 7 项通过，前端 13 个文件 53 项通过。基线未指定隔离库，不作为数据库证据。

最终 Go 验证用 LEFIT_DATABASE_DSN 和 LEFIT_PHASE10_TEST_DSN 指向同一独立 lefit_phase10_test，启用 parseTime 和上海时区。未提供 Redis。测试文件保留原有数据库名称保护，避免误连常用业务库。

| 目录 | 实际命令 | 结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 退出 0，28 个测试包 ok。已有 Redis 条件测试跳过 |
| backend-go | `go test ./internal/journal -v -count=1` | TestJournalMySQL 和 TestJournalValidation 均 PASS。重复创建和去重测试触发预期的 1062 唯一键冲突，已由业务层处理 |
| ai-service | `uv run ruff check .` | 首轮发现 main.py 导入顺序问题，使用 `uv run ruff check app/main.py --fix` 后复跑通过 |
| ai-service | `uv run python -m pytest` | 134 项，127 通过、7 跳过。另用 -q -rs 确认跳过知识评估 1、意图评估 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 14 个文件、59 项通过。新增 journal.test.ts 6 项 |
| frontend | `npm.cmd run lint` | 通过，最终无警告 |
| frontend | `npm.cmd run build` | 通过，1661 个模块。主 JS 2153.14 kB，gzip 682.32 kB，Vite 提示有分块超过 500 kB |

开发中修复了 Go 测试导入重名、月历计算缺失变量、Vue 属性重名、模板换行和 Python 导入排序。核对文件生命周期后将日页原图及两种派生风格都纳入引用保护。文件确认已有风格时沿用返回值，避免因个人默认风格不同额外派生。签名更新失败可退回原图。

## 验收证据

**实测环境**　Playwright 驱动 1440×960 Chromium，浏览器时区 America/New_York。使用 Vite 构建产物、回环 Gin 真实业务路由、隔离 MySQL。通过临时 Go test overlay 启动夹具，第二轮接通真实 Go AI HTTP 客户端、FastAPI 鉴权路由、模型 SDK 和本地兼容响应服务。登录和身份、上传及签名、图片字节、任务完成状态和模型供应商均为测试替身。离线浏览器脚本使用合成占位图，只核对数据及交互。另由 Python test_sticker_renderer 在本机真实加载 u2netp 权重并验证两种透明 PNG。临时服务和独立 MySQL 已关闭，业务路径无模拟数据。

| 必验项 | 本轮结果 |
|---|---|
| 两餐、两张生活照、文字混排 | 浏览器初始两张餐照。右栏上传两次，添加文字层和正文、选择心情，自动排版后切换抠图、调整缩放与旋转、置顶并拖动。生活照识别请求数为 0。五层在刷新前后逐项比较 CSS 位置、变换和 z-index 相等，选中层保留 cutout、1.05 倍、5 度。日汇总仍为 240–280 kcal |
| 历史打卡与仅生活日期 | 升级库保留旧餐照和坐标。Go 读取旧打卡时日页版本 0，手帐月历仍空。Vue 验证同贴纸分组、原坐标相对位置和风格。MySQL 验证 12 月 1 日纯文字与 2 日纯生活照均列入月历，后者营养 empty |
| 重复派生、失败和恢复 | MySQL 同一原图两次申请 cutout 返回同一 ID，引用查询和清理候选均保护相关文件。Vue 注入 pending → failed → retry → ready，验证显示原图、同任务重试、替换贴纸和卸载后不再轮询 |
| 只移除引用、源删除与移日 | MySQL 只移除一个餐照层后两餐摄入下限仍为 240。删除另一条打卡后只清除关联图层，旧页带失效源再次保存被拒。软删除测试文件后 GET 不再含该图层。跨日更正后直接查库关联数为 0 |
| 并发、撤销与重做 | 同版本两个 Go 并发写入分别返回 200、409。浏览器双标签页同时打开空日页，第二页提交遇冲突且仍保留文字。首页移出、撤销、重做、再撤销，保存刷新后恢复五层。Vue 另核对撤销后的实际 PUT 内容 |
| AI 超时、迟到与隐私 | Python 测试拒绝无内部密钥、额外图片或正文、无事实、坏输出。浏览器在响应前另写草稿，迟到结果被丢弃。Vue 测试中途改正文和草稿且只提交自愿短句。第二轮本地模型端核对只有三字段。四次点击含一次重复，共三次上游请求。延迟 13 秒时 FastAPI 约 10 秒返回 504，Go 保留空候选，页面继续写并保存 v2，刷新可读。Go 另验证相同超时输入不重复调用 |
| 跨月、返回、加载恢复 | 浏览器首次日页请求注入 502，点「重试加载」恢复。从 11 月 30 日翻至 12 月 1 日，七天图仍显示上月区间。纯文字保存刷新后月历标识存在，浏览器返回原日仍是五层。Vue 覆盖闰月、月末和跨年 |
| 资源归属与签名过期 | Go 验证未登录 401、他人文件 404、他人日页为空、错日引用 404。Vue 对签名图片触发加载错误，重签一次加载新地址，第二次失败停止重试，切换空 ID 后清理旧图 |

## 未验证范围与复验

- 未连接真实 STS、OSS、Bucket CORS、生产 HTTPS、物理摄像头、真实登录刷新、外部模型或真实计费。未实测真实旧私图的访问、远端签名到期或 OSS 与异步 worker 全链路。未运行真实 Redis、PostgreSQL 和外部模型评估。没有使用管理员真实会话联调。AI 结构校验和提示词不能保证所有语义准确，需用户核对。
- 去重采用保守策略。超时、服务中断或进程退出后同一日期相同输入可能持续无法获得 AI 候选，仍可使用本地模板或手动编辑。纯布局、正文变化不改变模型输入摘要。无跨标签实时推送，其他标签页已加载的内容在重新读取时更新。撤销历史最多 80 步，仅当前页面有效。
- 复现实库测试时准备隔离 MySQL 8 空库 lefit_phase10_test，先确认两个 DSN 都指向它，连接参数包含 `parseTime=true&loc=Asia%2FShanghai`。在 backend-go 执行 `go run ./cmd/migrate up` 和 `go test ./internal/journal -v -count=1`，应显示两个 PASS。测试会生成随机账号与合成记录。不要在常用数据库运行。
- 真实环境复验按 [README](../README.md) 启动获准的开发服务，确认版本 14。使用两个测试账号，按开头步骤完成两餐两生活照混排、双标签页保存、切风格和撤销刷新。用第二个账号验证无法打开第一个账号的文件。只用可授权照片，网络面板核对生活上传没有 recognitions，润色没有私图或正文。不要复制凭证和签名地址。

## 交接入口

- 前端复用 api/journal.ts、components/checkin/journal.ts、JournalEditor.vue、JournalPhoto.vue、JournalCalendar.vue。CheckinView.vue 汇合旧打卡、日汇总和月历。只读扩展位置为 training-summary 空插槽。
- Go 入口为 internal/journal.Register，page.go 负责日页、引用与月历，polish.go 负责服务端事实和去重。饮食事实仍由 internal/checkin 维护，签名、派生和清理由 internal/file 负责。
- Python 路由 app/api/routes_journal.py，提示词 app/prompts/journal.md。保留历史验收记录，未开始下一阶段。
