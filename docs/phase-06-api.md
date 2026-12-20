# 阶段 06 API 说明

规范性来源：`00`、`01 §01.3.3`、`06`。本文件记录阶段 06 实际实现的公开接口与 Go→Python 内部契约；错误码见 `docs/error-codes.md`。

> 阶段 10 的增量契约见 [饮食打卡验收与 API](phase-10-acceptance.md)。照片确认使用最后预览的令牌，重算不续期。手动录入、整条更正、删除和汇总状态以该文档为准。

## 1. 文件上传与确认

- `POST /api/v1/files/presign`：`purpose` 使用 `food_image` 或 `chat_image`；图片 ≤8MB，仅 JPEG/PNG。
- `POST /api/v1/files/:id/confirm`：可选 body：

```json
{ "sticker_style": "pixel" }
```

返回原图信息与 `sticker`：

```json
{
  "file_id": 33,
  "status": "ready",
  "mime_type": "image/jpeg",
  "size_bytes": 18976,
  "width": 800,
  "height": 600,
  "sticker": {
    "file_id": 34,
    "original_file_id": 33,
    "status": "pending",
    "sticker_style": "pixel",
    "style_version": "u2netp-pixel-v1",
    "error_key": "",
    "low_confidence": false
  }
}
```

`food_image` 自动创建贴纸行；`chat_image` 不自动创建。贴纸创建失败或配额超限只降级，不阻断原图确认。

## 2. 贴纸

- `POST /api/v1/food/stickers`：`{"original_file_id":33,"sticker_style":"cutout"}`，幂等。
- `GET /api/v1/food/stickers/:id`：查询状态。
- `POST /api/v1/food/stickers/:id/retry`：仅 `failed` 可重试。

唯一键：`(parent_file_id, variant, sticker_style, style_version)`。同一原图不同风格各自生成、各自占用每日配额；配额超限返回 `429 FOOD_STICKER_QUOTA_EXCEEDED`。

## 3. 识别

- `POST /api/v1/food/recognitions`：`{"file_id":33,"question":"..."}`。
- `POST /api/v1/food/recognitions/recalculate`：`{"recognition_token":"...","items":[...]}`。

识别结果包含 `recognition_token`、`items`、总量区间、宏量区间、`assumptions`、`needs_clarification`。`recognition_token` 为 HMAC 短期令牌，10 分钟有效，不落库。仅修正份量时按原识别结果线性缩放，不再次调用视觉模型。

`non_food` 项营养字段为 `null`，不进入热量/宏量汇总。

## 4. 打卡

- `POST /api/v1/food/checkins`：确认打卡，`request_id` 幂等。
- `GET /api/v1/food/checkins?date=YYYY-MM-DD`
- `GET /api/v1/food/checkins/:id`
- `PUT /api/v1/food/checkins/:id/layout`
- `GET /api/v1/food/summary?date=YYYY-MM-DD`
- `GET /api/v1/food/calendar?month=YYYY-MM`

`checkin_date` 由服务端按 `Asia/Shanghai` 派生，不信任浏览器时区。排版坐标为 0–1 相对值；非法坐标返回 `400 FOOD_ITEM_LAYOUT_INVALID`。贴纸未就绪时确认打卡允许 `sticker_file_id` 为空，派生完成后异步回填，且不回写热量。

### 4.1 规划目标确认

`PUT /api/v1/profile/targets`

```json
{
  "daily_calorie_target_kcal": 1900,
  "daily_protein_target_g": 140,
  "confirmed": true
}
```

`confirmed` 必须为 `true`；未确认返回 400。该接口只更新两个目标字段，不做其他档案覆盖。

## 5. 聊天图片

`POST /api/v1/chat/sessions/:id/messages`

```json
{
  "message_id": "uuid",
  "content": "这个苹果多少热量？",
  "image_file_id": 33
}
```

`content` 与 `image_file_id` 至少一个非空；图片必须属于当前用户且已确认。消息响应返回 `image_file_id`。

## 6. Go → Python 内部接口

共享密钥 `X-Internal-Key`，仅容器内网：

- `GET /internal/v1/images/:file_id/content`：返回原图真实字节；仅 `food_image`/`chat_image`、`ready`、未删除。
- `POST /internal/v1/vision/recognize`：非流式识别；Python 通过上述接口取真实图片字节，不接受路径、object key 或公开 URL。
- `POST /internal/v1/imaging/sticker`：本地 ONNX 抠图；返回 `image_base64`、宽高、SHA256、`low_confidence`。
- `GET /internal/v1/users/:id/checkin-summary?days=7`：nutrition 规划读取真实打卡摘要。

视觉识别请求：

```json
{
  "request_id": "uuid",
  "user_id": 39,
  "file_id": 33,
  "mime_type": "image/jpeg",
  "width": 800,
  "height": 600,
  "question": "这个苹果多少热量？"
}
```

贴纸请求：

```json
{
  "request_id": "uuid",
  "user_id": 39,
  "source_file_id": 33,
  "sticker_style": "pixel",
  "style_version": "u2netp-pixel-v1",
  "target_long_edge": 512,
  "max_bytes": 204800
}
```

## 7. 文件生命周期

- 被聊天消息、打卡原图、贴纸明细、器械或知识文档引用的文件，`DELETE /files/:id` 返回 `409 FILE_IN_USE`。
- 私有图片/贴纸在 24 小时宽限期后仍无业务引用时，由清理 worker 软删并异步删除 OSS 对象；不使用 OSS 生命周期规则代替业务删除。