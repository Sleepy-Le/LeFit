# 阶段 03 验收汇总（03.6）

- 验收日期：2026-12-03
- 范围：`00-通用约束.md`、`01-工程骨架与鉴权.md`、`02-健身档案与器械.md`、`03-聊天与AI基础.md`
- 环境：Windows 11 / Go 1.27.3 / Node 24.15.0 / npm 11.12.1 / Python 3.13.2 / uv 0.12.17
- MySQL：8.0.36，Docker `lefit-mysql-dev`，`127.0.0.1:3307`
- Redis：Redis Stack 7.2.0-v10，Docker `lefit-redis-dev`，`127.0.0.1:6379`
- 模型：真实 DeepSeek 兼容接口（密钥来自 `ai-service/.env`）；另用本地假 OpenAI 兼容服务做过确定性错误/取消测试
- 迁移版本：6（dirty: false）
- 自动化统计：Go 130 个测试通过；Python 常规测试 32 passed / 1 skipped，真实模型评测单独 1 passed；前端 22 个测试通过
- 结论：阶段 03 的代码、迁移、API、SSE、前端、Redis 清理、真实 general/3001/标题与真实 intent 评测均已验证；长会话摘要、真实并发压力和多实例仍未执行，单独列出

## 自动化验证

```text
$ go build ./...                    → 退出码 0
$ go vet ./...                      → 退出码 0
$ go test ./... -count=1            → 全部包 ok；130 个 PASS
$ uv run ruff check .               → All checks passed
$ uv run pytest -q                  → 32 passed, 1 skipped
$ RUN_REAL_AI_TESTS=1 uv run pytest tests/test_intent_eval.py -q → 1 passed
$ npm run typecheck                 → 退出码 0
$ npm run test                      → 6 个文件、22 个用例通过
$ npm run lint                      → 0 errors, 0 warnings
$ npm run build                     → 1577 modules，1,184.71 kB（仅 chunk 体积警告）

$ go run ./cmd/migrate up           → version: 6 dirty: false
$ go run ./cmd/migrate down 1       → version: 5 dirty: false
$ go run ./cmd/migrate up           → version: 6 dirty: false
```

Python 常规测试中的跳过项为 `tests/test_intent_eval.py`，默认需要 `RUN_REAL_AI_TESTS=1` 才执行；本机已在提供真实密钥后单独执行并通过（1 passed，7 条用例）。

## 03.6 逐条验收

| 条款 | 结论 | 证据 |
|---|---|---|
| 1. 正确配置时完成真实文本问答；缺配置、上游超时和供应商错误不变成伪成功 | 通过 | 真实 DeepSeek 返回 `meta`、多个 `delta`、`result`、`done`；general 回答 314 字符，`done` 返回 `input_tokens=209`、`output_tokens=165`，MySQL 助手消息 `completed`、`intent=general`。缺密钥启动失败由 `test_config.py` 覆盖；上游超时由 Go `TestStreamChatMapsResponseHeaderTimeout` 和 Python 错误映射测试覆盖；供应商 500 冒烟返回 SSE `3003 AI_UPSTREAM_ERROR`，无伪成功。 |
| 2. 会话隔离、thread_id 绑定、最近 10 轮/300 字摘要、标题回退和 checkpoint 清理 | 通过（10 轮/300 字为单测） | 真实 A/B 用户：B 读取 A 会话返回 `2013 CHAT_SESSION_NOT_FOUND`。`chat_sessions.thread_id` 唯一且由 Go 生成；客户端 DTO 不接收 thread_id。`TestPrepareStreamCreatesPairAndLastTenRounds`、`TestBuildHistoryKeepsLastTenRounds` 覆盖最近 10 轮；真实模型生成标题“睡眠不足时的训练安排建议”，失败回退前 20 字；`TestRunStreamGeneratesTitleAndSummary` 覆盖 300 字摘要与摘要水位。删除会话后 Redis 中该 thread 的 key 从存在变为 0 个。 |
| 3. SSE 心跳、任意分块解析、取消、客户端断开、message 幂等、会话/用户并发限制 | 通过 | 真实慢流收到 `: ping`（请求开始约 15 秒）；Go `sse_test.go` 与前端 `sse.test.ts` 覆盖逐字节分块、UTF-8 跨块、CRLF、截断；真实断连后助手消息 `cancelled`；前端“停止生成”显示“已停止”；重复 message_id 第二次返回 `meta/result/done`，用户消息仅 1 条。真实并发 API：同会话第二路 `409/2015`；同用户已开两路后第三路 `409/2015`；流中同 message_id 返回 `409/2018`；断连/完成/主动关闭后名额释放，新请求可正常开始。 |
| 4. 五类 intent 不靠字符串匹配；未开放能力 3001；request_id 可追踪 | 通过 | 路由由 LangGraph 条件边 + Pydantic `IntentDecision` 决定，业务代码无关键词分支；`test_intent_router.py` 覆盖五类路由与追问优先。真实 intent 评测 7/7 通过（`RUN_REAL_AI_TESTS=1`）。真实“请给我制定一份一周训练计划”返回 `meta` 后 `error`，`code=3001`、`error_key=AI_CAPABILITY_NOT_AVAILABLE`，无 `result/done`，未回退 general；即使模型同时给出 `needs_clarification`，也优先返回 3001。SSE error 中 `request_id` 与 Go 日志一致。 |

## 真实环境冒烟证据

### 1. general 问答与持久化

```text
POST /api/v1/chat/sessions/1/messages
问题：睡眠不足时，训练安排上需要注意什么？请给三条建议。
event: meta       selected_agent=general
event: delta      多个增量片段
event: result     intent=general，正文 314 字符
event: done       finish_reason=completed，input_tokens=209，output_tokens=165，duration_ms=3426

MySQL chat_messages:
user      completed
assistant completed  intent=general  content=真实模型返回的训练建议
```

### 2. 未开放能力 3001

```text
问题：请给我制定一份一周训练计划。
事件：meta → error
error: code=3001, error_key=AI_CAPABILITY_NOT_AVAILABLE
无 result、无 done、无 delta，未回退 general
```

### 3. message_id 幂等

```text
第一次：meta → delta → delta → result → done
第二次：meta → result → done
数据库同一 message_id 的用户消息行数：1
```

### 4. 跨用户隔离

```text
用户 B GET 用户 A 的会话 → HTTP 404 / code 2013 / CHAT_SESSION_NOT_FOUND
```

### 5. 断连取消与前端停止

```text
真实断连：读取 meta 后关闭连接，助手消息最终 status=cancelled
浏览器“停止生成”：消息气泡显示“已停止”，会话记录可重新加载
```

### 6. 标题、会话管理与 checkpoint

```text
AI 标题：数据库 chat_sessions.title = 睡眠不足时的训练安排建议
重命名/置顶：PATCH 成功
归档后发送消息：409 / code 2016 / CHAT_SESSION_ARCHIVED
删除后读取：404 / code 2013 / CHAT_SESSION_NOT_FOUND
Redis thread key：删除前存在，删除后该 thread 匹配 key = 0
Redis 总 key：105 → 93（删除会话后）
```

### 7. 供应商错误

```text
假模型返回 500：
事件：meta → error
error: code=3003, error_key=AI_UPSTREAM_ERROR
无 result、无 done
```

### 8. 浏览器

浏览器部分使用假模型做确定性流式/停止测试；真实模型 general、3001 与标题通过 API 冒烟验证：

- 登录 smoke 用户；
- 打开 AI 聊天页，显示会话列表、历史消息与 Markdown 回答；
- 发送消息，assistant 占位从“正在思考…”更新为增量/完整回答（修复了原始对象不被 Vue 追踪的问题）；
- 点击“停止生成”，消息显示“已停止”；
- 新建会话后显示空状态；
- 会话归档/重命名/删除由真实 API 验证。

### 9. 并发限制

使用慢速假模型保持流不结束，Go 并发占位为真实实现：

```text
同会话：第一路已开，第二路 → HTTP 409 / code 2015 / CHAT_GENERATION_LIMIT
同用户：两个会话各开一路，第三个会话 → HTTP 409 / code 2015
流中幂等：同一 message_id 再次提交 → HTTP 409 / code 2018 / CHAT_MESSAGE_IN_PROGRESS
主动关闭/断连后：等待 2 秒，同会话新请求成功
正常完成后：立即发起新请求成功
```

## 03.5 交付范围核对

| 交付项 | 状态 | 说明 |
|---|---|---|
| Python 文本模型客户端、Go 内部 AI 客户端 | 完成 | `LLMClient`、`ai.Client`；DeepSeek 兼容配置；SSE 解析、超时与错误映射 |
| 会话/消息/引用迁移和 owner 校验 | 完成 | `000006_chat` 三表；所有查询带 `user_id`；真实 MySQL up/down/up |
| Go 内部 AI/档案接口与共享密钥 | 完成 | `GET /internal/v1/users/:id/ai-context`；独立 `:8081` 监听器；共享密钥 |
| 可取消的 Go/Python 流式链路 | 完成 | `fetch`/`AbortController` 前端；Go 心跳与落库；Python 流式取消 |
| 结构化 intent 路由与 general 回答 | 完成 | LangGraph 条件边、Pydantic 校验、五类 intent；未开放 3001 |
| 会话列表/新建/重命名/置顶/归档/删除 | 完成 | 后端 API 与前端会话列表；3.3.1 状态规则 |
| 标题生成与回退、历史摘要 | 完成（摘要为单测） | 真实模型生成标题“睡眠不足时的训练安排建议”；失败回退前 20 字；摘要异步生成 |
| Redis checkpointer 与删除清理 | 完成 | Redis Stack 真实验证；Go 删除会话后异步调用 Python 删除 thread |
| 前端 Markdown + DOMPurify | 完成 | `markdown-it` + DOMPurify，XSS 测试通过 |
| 3001 / 3002–3006 错误码登记 | 完成 | `docs/error-codes.md` |

## 未验证项（不并入通过结论）

| 项目 | 原因 | 后续 |
|---|---|---|
| 真实模型回答质量人工评分 | 已验证可用与 token 用量，未做质量评分 | 需要时按评测集人工评分 |
| 真实长会话 300 字摘要 | 需要 10 轮以上真实模型调用 | 补长会话冒烟 |
| 高并发压力/连接数极限 | 只验证功能并发，不做压测 | 后续按需压测；08 接管 Redis 限流 |
| 多实例一致性 | 当前为进程内占位 | 阶段 08 |
| HTTPS、Nginx 无缓冲、Docker compose | 属阶段 09 | 09 实现并验证 |
| CSRF、安全响应头、限流 | 属阶段 08/09 | 08/09 补齐 |
| 自动化 MySQL 集成测试/浏览器 E2E | 本次为真实 API + 浏览器人工冒烟 | 后续固化 |
| `npm audit` 报告 | `npm install` 报告 23 个漏洞（含传递依赖） | 本阶段未执行 `npm audit fix`，避免非计划升级 |

## 已知缺口

- 生成占位为进程内实现，进程崩溃后依赖启动时 `MarkStaleStreamingFailed`（10 分钟阈值）恢复，非后台周期任务。
- 删除正在生成的会话时，当前实现先物理删除会话并异步清理 checkpoint，未先取消活跃 SSE；活跃连接注册表与删除前取消由阶段 08 §08.4 接管。
- `http.Server.WriteTimeout` 全局设为 0 以支持长 SSE；08/09 需要补充连接与 drain 边界。
- AI 标题/摘要为异步生成，前端在本次流结束后刷新会话时可能仍显示回退标题，需下一次刷新才看到 AI 标题。
- `stream_usage=True` 已开启，真实 general 的 `done` 返回 `input_tokens=209`、`output_tokens=165`；其他供应商若不支持流式 usage，字段会保持 `null`。
- `chat_message_sources` 已含 `doc_id`、`section_path`，04 接入检索时仍需按 `04 §04.3.1` 最终对齐字段与引用回填。
- 前端生产包约 1,184 kB，仍有 chunk 体积警告。
- GORM 预期 `record not found` 仍输出非 JSON 日志噪声（阶段 01 已知缺口）。
- 开发库保留 smoke 用户；重新应用 `000006` 后聊天表被重建，历史 smoke 会话已清空。

## 交接

```text
已完成阶段：03 聊天、SSE、AI 服务基础、意图路由、Redis checkpoint

已验证（命令与真实输出）：
- go build / go vet / go test ./... → 130 PASS
- uv run ruff / uv run pytest → 32 passed, 1 skipped；真实 intent 评测单独 1 passed
- npm typecheck / test / lint / build → 22 tests, 0 warning, build 成功
- migrate up / down 1 / up → 6 / 5 / 6，dirty=false
- 真实 DeepSeek 服务 + Go+Python+MySQL+Redis Stack：
  general 真实回答与 209/165 token、真实 intent 评测 7/7、3001、
  幂等回放、跨用户 2013、断连 cancelled、前端停止“已停止”、
  真实标题、归档 2016、删除 2013、Redis thread key 清理、约 15 秒心跳
- 真实 API 并发：
  同会话第二路 2015、同用户第三路 2015、流中同 message_id 2018、
  完成/断连/主动关闭后名额释放
- 确定性错误/取消补充：假模型 500 → 3003；供应商超时由单测覆盖

未验证：
- 真实长会话摘要、高负载压力、多实例
- HTTPS/Nginx/compose、CSRF/限流/安全响应头

目录结构变化：
- backend-go/migrations/000006_chat.{up,down}.sql
- backend-go/internal/chat/{model,dto,repository,service,handler,limiter,stream}
- backend-go/internal/ai/{types,sse,client}
- backend-go/internal/profile/{internal_handler,internal_router,dto,service}
- backend-go/internal/middleware/internal_auth.go
- backend-go/cmd/api/main.go（公开 :8080 + 内部 :8081、SSE 写超时、stale 恢复）
- ai-service/{pyproject.toml,uv.lock,app,tests}
- frontend/src/{types/chat.ts,api/chat.ts,api/sse.ts,api/chatStream.ts,
  composables/useChatStream.ts,components/chat/*,views/user/ChatView.vue}
- docs/{error-codes.md,compatibility-matrix.md,phase-03-acceptance.md}
- README.md、.env.example、.gitignore
```