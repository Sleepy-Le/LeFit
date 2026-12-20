# SSE 事件表

> 规范性来源：项目提示词 `03 §03.4`。实现位置：Go `internal/chat/stream`、`internal/chat/service/stream.go`；Python `app/api/routes_chat.py`。

## 1. 连接与传输

- 唯一流式端点：`POST /api/v1/chat/sessions/{session_id}/messages`，请求体含 `message_id`（UUID）、`content`、可选 `equipment_id` / `image_file_id`。
- 响应 `Content-Type: text/event-stream`；每个事件使用单行 `data: <JSON>`，事件之间空行分隔：

```text
event: meta
data: {"message_id":"3f0c...","session_id":12,"selected_agent":"general","request_id":"6d1b..."}

event: delta
data: {"content":"先核对站距。"}

event: result
data: {"content":"先核对站距。","intent":"general","origin":"ai_generated","review_version":"23.1","needs_clarification":false,"clarification_question":null,"structured":null,"plan_id":null}

: ping

event: done
data: {"message_id":"...","finish_reason":"completed","input_tokens":512,"output_tokens":86,"duration_ms":2450}
```

- Go 每 15 秒发送一次 `: ping` 注释心跳；Nginx 关闭缓冲，不代替心跳。
- 客户端解析器必须处理任意网络分块、跨块换行与被截断的 UTF-8 多字节字符。

## 2. 事件定义

| 事件 | 方向 | 字段 | 说明 |
|---|---|---|---|
| `meta` | Python → Go → 浏览器 | `message_id`、`session_id`、`selected_agent`、`request_id` | 首个事件；`selected_agent` 为五类 intent 之一 |
| `progress` | 协议保留 | 由能力自行定义 | 当前停用，Go 遇到该事件按异常输出拦截 |
| `delta` | Python → Go → 浏览器 | `content` | 审核通过后分段发送，可多次或省略 |
| `sources` | Python → Go → 浏览器 | `items[]`：`source_type`、`source_id`、`doc_id`、`section_path`、`title`、`snippet`、`url`、`score` | 引用只能由检索结果生成；模型不得自造来源 |
| `result` | Python → Go → 浏览器 | `content`、`intent`、`needs_clarification`、`clarification_question`、`structured`、`plan_id`、`origin`、`review_version`、可选 `evidence` | 结构化结果（如训练计划 JSON）或追问；`plan_id` 仅在计划已保存时非空 |
| `done` | Python → Go → 浏览器 | `message_id`、`finish_reason`、`input_tokens`、`output_tokens`、`duration_ms` | 正常结束；Go 将 `finish_reason` 落为 `completed` 或 `cancelled` |
| `error` | Python/Go → 浏览器 | `code`、`error_key`、`message`、`request_id` | 与普通响应共用错误码；见 `docs/error-codes.md` |

- 服务端停用的能力：`error_key = AI_CAPABILITY_NOT_AVAILABLE`（`code=3001`），不回退为 general、空回答或模拟结果。
- 前端不得按 `message` 文案分支，只能使用 `code` / `error_key`。

## 3. 顺序、幂等与取消

- 正常顺序：`meta`→（可选 `sources`）→ `delta`* → `result` → `done`；失败时以 `error` 终止。
- 同一 `message_id` 幂等保存；重复请求返回已保存结果，不重复追加消息。
- 同一会话最多 1 个生成、同一用户最多 2 个生成；占位在取消、超时、连接断开时释放。
- 客户端停止或 `ctx.Done()`：Go 关闭上游连接、使 Python 停止生成；审核放行前丢弃候选正文，放行后保留已审核正文并标记 `completed` / `cancelled` / `failed`。已经输出文本后不得自动重跑整轮。
- `failed` 消息不进入后续上下文；`completed` / `cancelled` 按既定策略纳入。
- 姿态事件和饮食打卡使用普通 JSON 接口，不使用 SSE。
## 4. 阶段 18 依据和重放

`result.evidence` 和会话历史 `items[].evidence` 均可缺省。客户端也兼容旧的先 delta 后 sources 顺序。重放可能没有 delta，使用 result.content 恢复全文。

```json
{"content":"本轮只预览，计划未更改。","intent":"training_plan","needs_clarification":false,"clarification_question":null,"structured":null,"plan_id":null,"evidence":{"kind":"adjust","items":[{"record":"cycle","from":"2026-12-16","to":"2026-12-16","summary":"当前周期 · 今日排程 v1"}],"missing":["今日可用器械"]}}
```

- kind 为 review（统计、回顾或追问）、adjust（training_plan 调课预览）、context（专业结构化回答）。adjust 的 structured 与 plan_id 都为空。普通新计划仍按原协议生成待采纳模板。
- items 和 missing 各最多 8 项。记录类别为 training、food、pose、state、cycle、memory、profile、catalog。from 和 to 使用上海日期，表示统计区间、报告日期或本次读取日期。summary 最长 200 字。仅 pose 可有正整数 report_id。missing 为待核对事项，每条最多 120 字。
- Vue 将类别映射到本地页面，忽略自由文本中的跳转要求。只读回顾不生成公共 sources。公共来源的 source_id 对应实际 chunk_id。模型不得提供来源、跳转链接或调课凭据。
- 生成开始后停止或断开均保留原有取消语义。失败后「重新加载」只读已保存会话。客户端只在收到 HTTP 鉴权失败且尚未读流时尝试刷新身份。已输出内容后不会自动整轮重发。

## 5. 带引用的追问（阶段 19）

发送消息增加可选 [resource](phase-19-api.md)。事件名和终止规则不变。普通引用答复 intent 为 general，structured 和 plan_id 为 null，result.evidence.kind 为 review。items 恰好一项，新增 record 值 journal，其他为 catalog、pose、cycle。from 与 to 对应同一天，pose 的 report_id 必须等于请求 ID。风险路径沿用 risk_check。重放前复查资源可用性，历史读取时复查正文与引用。

```json
{"intent":"general","content":"已确认饮食 1 条，全天未确认。","needs_clarification":false,"clarification_question":null,"structured":null,"plan_id":null,"evidence":{"kind":"review","items":[{"record":"journal","from":"2026-12-07","to":"2026-12-07","summary":"手帐当日饮食与训练"}],"missing":[]}}
```

## 6. 阶段 23 发布条件

Python 在完整审核后才发送来源和分段。Go 仅提前发送受控的 meta 和注释心跳，收到匹配的 result 与 completed 终态并复核后才持久化候选、发来源与正文。审核失败只发一次 error，可能没有 meta。浏览器以 result 为准，同时呈现标识。固定求助回应和重放可省略 delta。不能按到达首段的时间推算模型首字延迟。

新结果要求 origin 为 ai_generated、ai_estimate 或 rule，review_version 为 23.1。历史缺标识按未知处理。Python 的生成文本和审核对象各限 64 KiB，Go 的单行缓冲和累计上游 data 各限 256 KiB，每轮最多 4096 段。超限、版本缺失或不符、结果与分段不一致、引用不合法均不发布候选。请求和复现见[阶段 23 验收](phase-23-acceptance.md)。
