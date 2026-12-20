# 阶段 19 桌面接口增量

公开路径前缀为 /api/v1，继续使用 Bearer、原响应封装和 X-Request-ID。所有样例均为合成数据。首页读 GET /daily-state/:date、/profile、/workouts、/cycles 与 /food/journal/:date，不新增聚合写接口。日页 GET 增加外层 page_id，保存 PUT 返回 data 示例为 `{"version":2,"page_id":48}`。空页 page_id 为 0。保存请求仍使用原 Page，服务端按本人和日期定位。历史 API 见[手帐](phase-11-acceptance.md)、[状态](phase-15-acceptance.md)和[周期](phase-16-acceptance.md)。

## 发送

USER 调用 POST /chat/sessions 创建会话，再 POST /chat/sessions/{id}/messages 并接收 text/event-stream。旧客户端可省略 resource。用户编号由 Go 认证上下文提供。不要把问题、正文、提案键放进 URL。

```json
{"message_id":"c5fc5aa0-eceb-44f2-a417-8e358ba5290c","content":"这份记录有哪些需要核对的地方？","resource":{"kind":"journal","id":48,"version":2}}
```

| resource 示例 | Go 校验及提供给 Python 的信息 |
|---|---|
| `{"kind":"journal","id":48,"version":2}` | 本人保存日页及当前版本，当日确认饮食、已有热量范围、完整度说明、结束训练与有效组。排除正文、图片和草稿 |
| `{"kind":"equipment","id":5}` | 现为 published，名称、简介和可用的第一步 |
| `{"kind":"pose","id":12}` | 本人完整有分的报告及关联会话，日期、动作、问题标签 |
| `{"kind":"cycle","id":36,"key":"<advice[36].key>"}` | ID 为排程 slot.id。按本人当前周期重算，键一致且未暂停、未过期，取排程日、理由和动作组数差异。只能解释 |

ID 必须为正安全整数。仅日页使用正版本，仅排程使用非空键。拒绝未知引用字段。引用不得与旧 equipment_id 或 image_file_id 同传。文本沿用 8000 字上限，页内输入限 500 字。网络中断可用同一 UUID 和相同请求重试，已终止的失败或取消要重新发送。追问只绑定本次请求，之后从普通聊天再发消息不会自动携带该引用。

内部 POST /internal/v1/chat/stream 在 X-Internal-Key 保护下收到 Go 生成的 resource，示例为 `{"kind":"pose","id":12,"date":"2026-12-07","summary":"深蹲规则提示：膝内扣。请结合机位和遮挡情况复核。"}`。摘要最长 1200 字。内部字段不接受浏览器透传。见 [SSE](sse-events.md) 和[错误码](error-codes.md)。
