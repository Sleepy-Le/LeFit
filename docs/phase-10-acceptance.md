# LeFit 阶段 10 验收记录 · 饮食识别、纠错与营养入账

2026-12-15，Windows 桌面。执行范围为 [10-nutrition.md](ai-prompts/10-nutrition.md)，未执行阶段 11。根目录没有 Git 仓库，本轮用文件清单和 SHA-256 对照跟踪源码。仅使用独立测试实例，未改变日常开发库、生产数据或部署配置。

**结论**　隔离 MySQL、Go 接口、Python 视觉路由、Vue 自动化与 Chromium 离线联调通过。100 g、120–140 kcal 调为 150 g 后，确认前、保存后、重新加载页面都显示 **180–210 kcal**。外部服务与设备的验证范围见第 6 节。

## 1. 实现与关键行为

- 桌面「饮食打卡」提供手动录入、相机拍照、选择图片。取景不上传视频。拍摄后释放轨道，可重拍或改选文件。关闭、离开、授权请求回来时已经取消等分支清理资源。JPEG/PNG、非空、上限 8 MB，确认后复用 STS、OSS 直传、文件确认和短期签名。
- 识别可再次追问。补充说明与修正提示随同一原图 ID 发送。失败后可重试或直接手动完成。改描述会使旧预览失效。相同原图再次识别后只保留最新会话，旧页面需重新识别。
- 改份量后合并 320 ms 内的连续输入，基于同一初始结果重算，避免累积舍入。页面按请求顺序丢弃迟到响应，重算中隐藏旧数值、禁止保存。逐项和合计展示 kcal 与蛋白质、碳水、脂肪 g 区间，列出估算依据、置信度和假设。
- 更改食物名称、单位、非食物改食物需重新识别或手工填写。食物改成非食物时清除营养值。服务端验证签名、用户、原图、贴纸归属及父图、有效时间、预览版本和完整明细。新请求消费令牌与打卡写入同一事务。重试相同保存内容复用同一 UUID。
- 手动新增不依赖相机、视觉或 OSS。名称、正份量、单位、餐次、时间、整份热量上下限必填，单值可填相同上下限。未知宏量留空。手动记录无原图、贴纸或模型置信度，列表、日历和档案不会为其发起空文件签名。
- 本人可更正或删除整条打卡。更正表单修改名称、份量、单位或类别会清空原营养值，要求重新填入。事务内按本人 ID 锁定主表与明细，保留明细 ID、原图与贴纸排版，更新合计及上海日期。删除级联明细，原图和贴纸沿用既有文件生命周期。提交后失效档案 AI 上下文缓存。
- 汇总、日历、档案和 AI 读取已确认明细。仅生活照不产生摄入或目标差额。宏量只要有一项未知，对应合计就为 null。AI 平均值按有食物的自然日数计算，蛋白质按上界计。连续打卡沿用既有记录日口径，可含生活照。跨日更正后页面跳到目标日，旧日再次读取立即生效。

## 2. 文件清单

路径相对于项目根目录。下列清单不含构建输出、测试缓存和临时联调脚本。

| 范围 | 新增 | 修改 |
|---|---|---|
| backend-go/migrations/ | 000013_nutrition.up.sql、000013_nutrition.down.sql | 无 |
| backend-go/internal/checkin/ | service/entry.go、nutrition_integration_test.go | dto/dto.go、handler/handler.go、model/checkin.go、repository/repository.go、router.go、service/service.go、service/service_test.go、service/token.go |
| backend-go/internal/ | 无 | file/service/service.go、profile/service/service.go |
| ai-service/ | 无 | app/api/routes_vision.py、app/clients/vision.py、app/prompts/nutrition_recognition.md、app/schemas/nutrition.py、tests/test_vision_routes.py |
| frontend/src/components/checkin/ | EntryDialog.vue、PhotoPicker.vue、PhotoPicker.test.ts、nutrition.ts | DailySummaryCard.vue |
| frontend/src/ | views/user/CheckinConfirmView.test.ts | api/checkin.ts、types/checkin.ts、views/user/CheckinConfirmView.vue、views/user/CheckinView.vue、views/user/ProfileView.vue |
| 文档 | docs/phase-10-acceptance.md | README.md、docs/architecture.md、docs/data-model.md、docs/error-codes.md、docs/phase-06-api.md |

## 3. 数据库与回退

MySQL 迁移 000013。未修改 000001–000012。PostgreSQL 和 Redis 无模式变更。

- food_checkins.original_file_id 允许 NULL，保留原外键。沿用 (user_id, request_id) 唯一键。
- food_checkin_items.source 接受 recognition、user_corrected、manual。非食物无营养值约束继续有效。
- 新增 food_previews，以 file_id 为主键，保存 user_id、session_id、revision、consumed。每个文件只占一行，重识别覆盖，原图或用户物理删除时级联。无图片、签名 URL、令牌正文或营养明细。令牌有效期由 Go 验签时判断。
- 本轮在独立回环 MySQL 8.0.36 上建立 lefit_phase10_test、lefit_phase10_upgrade。空库执行 up 得到 13，dirty=false。第二库回到 12，写入一组测试原图、贴纸、打卡和明细，再执行 up → down 1 → up，版本 13 → 12 → 13，均 clean。三次联查原图 ID 1、贴纸 ID 2、120–140 kcal 均未改变。
- 回退前暂停写入并备份，先执行下列只读查询。两项均为 0 时才能在 backend-go 执行 `go run ./cmd/migrate down 1`，之后核对版本 12 和旧数据。预览元数据随回退移除，恢复后重新识别。

```sql
SELECT COUNT(*) FROM food_checkins WHERE original_file_id IS NULL;
SELECT COUNT(*) FROM food_checkin_items WHERE source = 'manual';
```

已有手动记录时保留版本 13 和完整备份，在独立库恢复升级前快照用于旧版核对，保留新库的后续写入，待兼容版本恢复使用。禁止直接 down、清除手动记录或补虚假图片。实测向含 3 条手动记录的隔离库直接执行 down SQL，首条 ALTER 被 MySQL 1138 拒绝，仍为 3 条、原图可空、预览表存在。此负例未走迁移器，避免写入 dirty 标记。

## 4. API 与字段示例

公开前缀 `/api/v1/food`。沿用请求标识、鉴权和响应封装，以下展示请求体或 data 字段。身份来自当前认证上下文，管理员无额外读取权。

| 操作 | 变化与响应 |
|---|---|
| POST /recognitions | 复用 file_id、question。追问时显示 needs_clarification 和 clarification_question。返回 recognition_token、expires_in、items、总区间与 assumptions。有效期 10 分钟 |
| POST /recognitions/recalculate | 新增可选 revision。桌面端带初始令牌和递增版本，旧客户端省略时按所持令牌版本加一。返回新令牌和剩余秒数，不续时、不调用视觉 |
| POST /checkins | 仅照片确认。必须带最后预览的令牌和与之匹配的全部条目。保留 request_id 幂等和布局字段。返回 data.checkin |
| POST /checkins/manual | 新增。仅 food，服务端生成明细键和来源。返回 data.checkin，original_file_id 为 null |
| PUT /checkins/:id | 新增。提交餐次、时间、UUID 和按原顺序带 id 的完整明细，营养值由用户确认。保留原创建幂等键。返回 data.checkin |
| DELETE /checkins/:id | 新增。返回 data.deleted=true。越权或不存在返回 404 |
| GET /checkins、GET /checkins/:id、PUT /checkins/:id/layout | 响应允许 original_file_id=null、明细 source=manual。列表参数 date。旧照片布局仍可用 |
| GET /summary?date=YYYY-MM-DD、GET /calendar?month=YYYY-MM | 新增 nutrition_status 与 calories_known。日历 cover_file_id 可为空 |
| GET /internal/v1/users/:id/checkin-summary?days=7 | 仅内部鉴权。新增 nutrition_status，recent 排除非食物。无食物时 available=false，平均值为 null。查询失败为 unavailable |
| POST /internal/v1/vision/recognize | 复用鉴权和字段，校验唯一明细键、宏量成对和区间顺序，缺项不做部分求和。收紧异常日志，避免记录模型私有输入 |

nutrition_status 取 empty（无记录）、photo_only（仅生活照）、partial（缺营养值）、complete（四项齐全）。为兼容旧客户端保留整数热量字段，显示前先看 calories_known。只有为 true 时 0–0 才表示已知零热量。缺失宏量不影响已知热量。

**追问与重算**　首次提交 `{"file_id":11}`，追问后提交 `{"file_id":11,"question":"米饭"}`。下例中的令牌是字段占位，客户端必须使用响应中的实际值。

```json
{
  "recognition_token": "<初始识别令牌>",
  "revision": 3,
  "items": [{"item_key":"0","name":"米饭","category":"food","portion_value":150,"portion_unit":"g"}]
}
```

**照片确认**　使用刚才重算返回的令牌。以下日期为样例，验收时改为测试当天并生成新 UUID。

```json
{
  "request_id":"a26c22a0-4b2b-4e91-a904-114b7c914a9e",
  "meal":"lunch","occurred_at":"2026-12-15T12:00:00+08:00",
  "recognition_token":"<最后预览令牌>",
  "items":[{"item_key":"0","name":"米饭","category":"food","portion_value":150,"portion_unit":"g","position_x":0.3,"position_y":0.35,"scale":1,"rotation":0,"z_index":0}]
}
```

**手动新增与更正**　更正复用下例，每个 items 元素另加详情返回的 id。每次独立保存生成新 UUID，网络重试保留同一 UUID。份量最多两位小数，热量为非负整数，蛋白质、碳水、脂肪各自上下限成对且最多一位小数，可都为空。餐次支持 breakfast、lunch、dinner、snack。新增或改时间限最近 30 天，保留 5 分钟时钟容差。

```json
{
  "request_id":"0c6d3907-3758-4780-82b8-6d4da2338f88",
  "meal":"snack","occurred_at":"2026-12-15T15:30:00+08:00",
  "items":[{
    "name":"米饭","category":"food","portion_value":150,"portion_unit":"g",
    "calories_min":180,"calories_max":210,
    "protein_g_min":3,"protein_g_max":4.5,
    "carbs_g_min":null,"carbs_g_max":null,"fat_g_min":null,"fat_g_max":null
  }]
}
```

输入不合法返回 400 AUTH_INVALID_INPUT。失效、越权令牌、未完成追问、过时版本、换请求号重放返回 410 FOOD_RECOGNITION_EXPIRED。原图、贴纸和打卡归属失败分别使用现有 FILE_NOT_FOUND、FOOD_STICKER_NOT_FOUND、FOOD_CHECKIN_NOT_FOUND。升级前已签发且没有会话号的短期令牌须重新识别。

## 5. 本轮实际测试与验收证据

**修改前基线**　Go 在 backend-go 运行 `go test ./internal/checkin/... ./internal/file/... ./internal/profile/... -count=1`，相关包通过。ai-service 运行 `uv run python -m pytest tests/test_vision_routes.py`，6 项通过。frontend 运行 `npm.cmd run test`，11 个文件 47 项通过。基线不代表外部服务实测。

**最终检查**　Go 1.27.3、Python 3.13.2、Node 24.15.0。Go 的 LEFIT_DATABASE_DSN 和 LEFIT_PHASE10_TEST_DSN 都指向独立 lefit_phase10_test，启用 parseTime=true 与 loc=Asia%2FShanghai。未提供 Redis 测试地址。

| 目录 | 实际命令 | 结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 退出 0，27 个含测试的包报告 ok。阶段 10 真实 MySQL 用例另行单跑也通过。依赖 Redis 的既有测试按环境条件跳过 |
| ai-service | `uv run ruff check .` | 首轮新增测试两行超长，格式化后复跑通过 |
| ai-service | `uv run python -m pytest` | 收集 133 项，126 通过、7 跳过。跳过知识评估 1、意图评估 1、Redis 缓存 1、PostgreSQL 存储 4。视觉路由 7 项通过 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 13 个文件，53 项通过，含新增 6 项 |
| frontend | `npm.cmd run lint` | 修正模板格式后通过，无警告 |
| frontend | `npm.cmd run build` | 通过，Vite 转换 1650 个模块。主 JS 约 2.14 MB，gzip 约 675 KB，保留大于 500 kB 的分块提示 |

**接口与浏览器证据**　使用 1440×960 的 Playwright Chromium，浏览器时区设为 America/New_York，验证上海日期。前端使用 Vite 构建产物。临时测试进程在回环地址接通 Vue、Gin 实际打卡路由、Go AI HTTP 客户端、FastAPI 实际视觉路由、Pydantic、MySQL 8.0.36。登录和用户身份由测试夹具注入，图片读取、签名、视觉模型及视频输入为离线替身，图片加载使用占位字节。只对测试请求模拟断网、502，业务代码未加入演示结果。测试进程已停止。

| 验收项 | 证据与结果 |
|---|---|
| 固定样本、连续编辑 | Chromium 在同一项快速输入 130、135、150，重算中按钮禁用，共一次重算。100 g、120–140 kcal 变为 150 g、180–210 kcal，确认后和刷新后相同。TestNutritionHTTPMySQL 另核对预览和 GET 详情。CheckinConfirmView.test.ts 验证迟到响应不覆盖最新预览 |
| 追问、故障恢复 | Chromium 首次识别注入 502，点重试，再经两次追问，补充“米饭”后重算确认。Python 测试核对 question 透传和缺宏量的汇总。前端测试覆盖请求失败后的重试入口与令牌计时失效，未注入真实供应商超时 |
| 改菜品、改单位、切换类别 | TestPreviewCorrectionsAndClarification 拒绝旧营养改名、换单位和非食物直接转食物，食物转非食物后宏量为空、日状态 photo_only、AI 无饮食均值。Vue 用例验证改名、改单位和改描述禁用确认 |
| 过期、重放、越权与并发 | Go 服务测试覆盖跨用户令牌、过期和贴纸归属错误。Gin + MySQL 测试覆盖无身份 401、他人文件或记录 404、缺令牌 400、旧版本和重放 410。8 个并发同请求号保存返回同一 ID。更正后贴纸 ID 保留 |
| 相机与选图 | Chromium 合成相机实测取景、拍摄、重拍、取消，取消前未请求文件 API。PhotoPicker.test.ts 覆盖授权迟到时停轨、拒绝后选择文件、确认前不申请凭证及确认上传调用顺序 |
| 无图手动、零值和缺失 | Chromium 在未调用视觉接口时手动保存，模拟服务端落库后丢响应，重试 UUID 相同。刷新后可读，无文件签名请求。TestManualValidationTotalsAndInvalidation 覆盖倒置区间、负值、单边缺失、零值、同日多餐和缓存失效回调 |
| 更正、删除和返回 | Chromium 将手动样本改名、改营养并移至前一天，删除后返回原日。MySQL 测试核对旧日 empty、新日 210 kcal 上界、AI 上界 210，删除后新日 empty、AI 不可用 |
| 旧照片与贴纸 | 升级库的历史样本在 Chromium 显示 120–140 kcal、贴纸缩略图，点击可打开原图。验证的是原有 ID 和页面读取逻辑，未读取真实用户图片 |

浏览器初测发现格式化后的多语句点击表达式造成 Vite 编译错误，已改为独立函数，再构建并复跑上述流程通过。手动重试的网络错误和首次识别的 502 均为受控故障注入。

## 6. 尚未验证与限制

- 未使用真实阿里云 STS、OSS、Bucket CORS、签名 URL、百炼视觉、真实摄像头或生产 HTTPS。未验证真实模型准确度、真实服务超时、旧私图可访问性或真实异步贴纸生成全链路。
- 未连接真实 Redis 执行档案缓存读写。已检查写后失效回调与 Go 摘要数据，未验证缓存故障、并发缓存重建或真实 AI 聊天回复。浏览器联调未覆盖真实账号登录和刷新令牌流程。
- 用户确认前的识别与手动表单保存在页面内存。重新加载确认页会对同一原图重新识别，未保存输入会丢失。请求号复用范围是当前表单中相同内容的重试。更正保留原明细数量和顺序。无照片界面一次新增一个食物，可连续添加多条。
- 未对用户现有数据库执行迁移，未部署。测试目录中的临时数据不可作为日常业务数据。Docker 引擎当时未运行，数据库验证使用本机独立实例。

## 7. 人工复验步骤

1. 按 [README](../README.md) 准备获准的开发测试环境。先备份并确认 DSN 指向隔离库，在 backend-go 执行 `go run ./cmd/migrate up` 和 `go run ./cmd/migrate version`，应看到版本 13 且 dirty 为 false。启动 Go、Python 和前端，浏览器用 localhost 或 HTTPS 登录普通用户。
2. 若要重现固定值和并发测试，另建专用空库 lefit_phase10_test 并完成迁移，设置 LEFIT_PHASE10_TEST_DSN 指向该库，启用 parseTime 和上海时区。在 backend-go 执行 `go test ./internal/checkin -run TestNutritionHTTPMySQL -v -count=1`。确认输出 PASS 而非 SKIP。测试会创建随机测试账号和样本。真实模型不保证输出固定区间。
3. 打开「饮食打卡 → 手动录入」。输入名称、100 g、餐次、上海时间和 120–140 kcal，宏量留空。保存并刷新，检查来源、区间、缺失提示与无原图按钮。再录入热量和三组宏量上下限全为 0 的样本，确认零值可见。试填倒置区间应被阻止。
4. 打开「相机拍照」，先拒绝权限，验证能改选文件或取消后手动录入。再允许，拍摄、重拍、取消，确认摄像头指示灯熄灭。检查浏览器网络面板，确认上传前不应调用 presign。仅用获准测试照片验证上传，勿复制临时凭证或签名 URL。
5. 选择 JPEG/PNG，确认上传。若模型追问，补充食物、份量、做法，点「重新识别」。改份量并观察每项及合计；重算中不能保存。改菜名或单位后应要求重识别或手动录入。改为非食物应不再计营养。等待 10 分钟或在另一页重新识别同一原图，旧预览应无法新建打卡。识别失败时检查重试和手动入口。
6. 确认后刷新，核对记录、原图、贴纸、日历和档案。更正到前一天，查看两天汇总并刷新；再删除，检查空态。测试账号 B 与管理员均不应能按 ID 获取账号 A 的记录或图片。若有隔离 Redis 与内部调用环境，可在更正前后读取档案上下文和内部 checkin-summary，对照当天和近七日记录。不要从公开浏览器调用内部接口。

## 8. 后续交接

- 复用前端 api/checkin.ts、types/checkin.ts、components/checkin/ 下的弹窗、相机、上海时间与营养显示工具。展示图片前先判断 ID，显示摄入前先看 nutrition_status 和 calories_known。
- Go 的 service/entry.go 负责手动写入和更正，service/service.go 维护识别、预览和统计，repository/repository.go 负责版本消费与记录事务。不要把预览表当成已确认饮食事实。
- Python 继续经鉴权内部 API 获取数据。真实联调优先核对 OSS 可达性、CORS、相机权限、模型配置和 Redis 缓存失效。历史验收文档保留。未开始阶段 11。
