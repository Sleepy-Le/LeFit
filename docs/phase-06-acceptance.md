# 阶段 06 验收记录

> 日期：2026-12-04
> 环境：Go 1.27.3、Node 24.15.0、Python 3.13.2、MySQL 8.0.36（3307）、PostgreSQL 16 + pgvector（5432）、真实 OSS `lefit-photo`、真实百炼 `qwen3-vl-plus`、本地 `u2netp.onnx`
> 结果：构建与自动化测试通过；核心图片/贴纸/打卡链路真实执行。未执行项在文末列出。

## 1. 构建与测试

| 项目 | 命令 | 结果 |
|---|---|---|
| Go 构建 | `go build ./...` | 通过 |
| Go 静态检查 | `go vet ./...` | 通过 |
| Go 测试 | `go test ./... -count=1` | 全部包通过 |
| Python lint | `uv run ruff check app tests` | All checks passed |
| Python 测试 | `uv run python -m pytest -q` | **116 passed, 6 skipped** |
| 前端类型检查 | `npm run typecheck` | 通过 |
| 前端 lint | `npm run lint` | 通过 |
| 前端测试 | `npm run test` | **23 passed** |
| 前端构建 | `npm run build` | 通过（保留既有 bundle 体积警告） |

## 2. 迁移

在临时库 `lefit_stage06_test` 执行：

```text
migrate up    -> version 11 dirty=false
migrate down all -> version none
migrate up    -> version 11 dirty=false
```

开发库 `lefit` 已迁移到 11。`SHOW COLUMNS` 确认 `files.purpose/parent_file_id/variant/sticker_style/style_version/sha256/sticker_low_confidence/sticker_*`、`user_profiles.sticker_style`、`chat_messages.image_file_id`、`food_checkins`、`food_checkin_items` 存在；唯一键 `uq_files_sticker_variant(parent_file_id,variant,sticker_style,style_version)` 存在。

## 3. 06 §06.6 对照

| # | 条款 | 结果 | 证据 |
|---:|---|---|---|
| 1 | 五类 intent 真实执行，无 3001 | 通过 | 同一会话连续发送 general、nutrition、training_plan、exercise_guide、risk_check；`selected_agent` 分别为 `general/nutrition/training_plan/exercise_guide/risk_check`，全部无 error，四个专业 intent 返回结构化结果；未出现 `AI_CAPABILITY_NOT_AVAILABLE` |
| 2 | 跨轮 intent 切换 | 通过 | 上述同一会话跨轮切换；问题依次为睡眠恢复、练后饮食、一周三练减脂计划、深蹲动作、膝盖疼痛风险 |
| 3 | 语义不明先追问 | 通过（自动化） | Python 路由/聊天测试覆盖 `needs_clarification`；真实对话中图片无法判断时返回追问 |
| 4 | 图片不必然是打卡对象 | 部分通过 | 视觉路由空结果返回 `AI_VISION_NO_FOOD`；合成水瓶图真实视觉返回追问而非强行食物；未做真实非食物 OCR 打卡 |
| 5 | 食物图片真实进入视觉模型 | 通过 | `file_id=33` 真实 JPEG 经 OSS；Python 从 Go 内部字节接口读取，调用真实 `qwen3-vl-plus`；识别为苹果 `food`，热量 70–90 kcal，置信度 0.95 |
| 6 | 模型故障不伪成功 | 通过（自动化） | 视觉路由 502/422、模型错误映射测试；未把失败写为 result 或 0 热量 |
| 7 | 仅修正份量不重跑视觉 | 通过 | 同一识别令牌将份量 150g 改为 300g，重算 140–170 kcal；服务单测断言视觉调用次数保持 1 |
| 8 | 确认前不写打卡/目标 | 通过 | 识别、重算、打开确认页后 `food_checkins` 无新增；目标更新接口要求 `confirmed=true`，未确认返回 400 |
| 9 | 确认后字段完整 | 通过 | `food_checkins` 与 `food_checkin_items` 真实写入；包含餐次、发生时间、`checkin_date`、热量/宏量区间、原图、贴纸、置信度、来源、五个排版字段 |
| 10 | 跨天按 Asia/Shanghai | 通过 | 单测覆盖 12-04 23:59 与 12-05 00:01 分属两天；真实汇总 `2026-12-04` 正确；连续打卡按日期去重 |
| 11 | 抠图失败/超时只降级 | 通过 | 将贴纸 35 置为 `failed` 后仍成功确认打卡（`sticker_file_id=null`）；重试后 `ready`，异步回填为 35 |
| 12 | 同图重复触发只一份 | 通过 | 连续两次 `POST /food/stickers` 均返回同一 `file_id=35`；DB `cutout_count=1`；像素/抠图各一行 |
| 13 | 派生图不进入识别 | 通过 | 识别仅提交原图 `file_id=33`；Go 日志显示 Python 只读取 `/images/33/content`；派生图为 34/35，未进入视觉请求 |
| 14 | 越权读取被拒绝 | 通过 | 用户 B 读取用户 A 的文件 → `404 FILE_NOT_FOUND`；读取他人打卡 → `404 FOOD_CHECKIN_NOT_FOUND`；管理员私图访问有服务层单测 |
| 15 | `non_food` 不计热量 | 通过（自动化） | 识别/确认 schema、DB CHECK 与汇总测试；真实图片未稳定产出 non_food 项 |
| 16 | 排版 0–1 与换屏一致 | 通过（接口）；浏览器部分通过 | 非法 1.2 → `400 FOOD_ITEM_LAYOUT_INVALID`；合法值保存并回读 0.2；浏览器端拖动与保存成功；未做 375/1440 两屏坐标误差测量 |
| 17 | 默认 `pixel`、偏好跨设备 | 部分通过 | 档案契约默认 `pixel`；档案编辑页提供风格选择；未用两个浏览器实机验证跨设备 |
| 18 | 切换 `cutout` 生成第二份 | 通过 | 同图生成 34（pixel）与 35（cutout），均 `ready`；旧风格保留 |
| 19 | 不同风格各占配额 | 通过（单测） | `StickerDailyLimit` 与 `CountStickersCreatedSince` 单测；真实环境未把配额调到 1 做线上触发 |

## 4. 真实链路记录

- 上传：`file_id=33`，`food_image`，800×600，18976 bytes，OSS 直传并确认 `ready`。
- 识别：真实 `qwen3-vl-plus` 返回苹果 `food`，70–90 kcal，置信度 0.95。
- 贴纸：`file_id=34` `pixel` 366×448 5299 bytes；`file_id=35` `cutout` 371×402 37507 bytes；均为透明 PNG、长边 ≤512、≤200KB。
- 重算：150g→300g，140–170 kcal；未再次调用视觉。
- 打卡：真实写入 `food_checkins`/`food_checkin_items`；同日午餐、加餐两条；汇总热量 210–255 kcal，蛋白 0.9–1.5g（四舍五入后）。
- 排版：非法 1.2 返回 2032；合法保存返回 200。
- 文件保护：删除被打卡引用的文件 33 返回 `409 FILE_IN_USE`。
- 目标确认：未确认 400；`confirmed=true` 写入 1900 kcal / 140g。
- 贴纸失败回填：先置 35 `failed`，确认打卡项为空；重试后 `ready` 并回填 35。
- 聊天图片：`image_file_id=33` 进入 nutrition，返回 `food_analysis` 结构化结果。

## 5. 浏览器验证

- `/checkin` 显示当日汇总、日历缩略图、打卡卡片、贴纸画布与保存排版。
- `/checkin/confirm/33` 显示原图/贴纸预览、餐次、时间、可编辑名称/类别/份量、置信度、假设、风格切换与确认打卡。
- 切换 `抠图` 后生成并显示第二份贴纸；确认后跳转 `/checkin/2026-12-04`。
- `/chat` 显示用户上传图片、营养卡片、热量区间、估算假设与目标确认按钮。
- 首页和导航已加入“饮食打卡”。

## 6. 未执行 / 已知限制

- 真实管理员账号登录未成功（当前开发库管理员凭据不匹配），管理员私图拒绝仅由服务层单测覆盖。
- 未用真实照片稳定产出 `non_food` 项；该分支由 schema、路由和 DB CHECK 测试覆盖。
- 未把 `sticker.daily_limit` 调到 1 做真实 HTTP 配额触发；仅有单测。
- 未实测 10 分钟空闲释放后的 RSS 与真实冷启动耗时；ONNX 渲染已真实执行，但未记录冷启动秒数。
- 未做 375px/1440px 两屏坐标误差测量；浏览器拖动/保存已验证。
- 未做真实视觉供应商 5xx/超时的端到端故障注入；路由与错误映射测试覆盖。
- 未做自动化浏览器文件选择（上传通过真实 API + 直接确认页验证）。
- `docs/` 仍无阶段 05 独立验收记录；阶段 05 能力由现有代码与本轮五类 intent 真实回归间接覆盖。