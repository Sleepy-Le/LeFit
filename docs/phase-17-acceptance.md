# LeFit 阶段 17 验收记录 · 个人长期摘要与独立向量检索

2026-12-16，Windows 中文桌面。依据[阶段 17 任务书](ai-prompts/17-memory.md)和[阶段 16 验收](phase-16-acceptance.md)，复用[阶段 15 的事实窗口](phase-15-acceptance.md)、已结束训练的周期版本、内部鉴权、SSE 和 pgvector。项目根目录无 Git，按修改前后的 SHA-256 清单核对。未执行下一阶段，未改日常数据库或部署生产。

**结论**　隔离 MySQL 8.0.36、嵌入式 PostgreSQL 与 pgvector、Go 和 Python 回环 HTTP、离线固定向量、Vue 和 Chromium 验收通过。向量供应商和登录为测试替身。部署目标的原生 PostgreSQL 16、Docker 卷、Redis 和外部模型尚未实测。

## 桌面复验

1. 以 USER 登录，点顶部「长期记忆」。首次关闭且列表为空。读完处理说明点「同意并开启」。不会自动批量导入历史。
2. 选「训练偏好」或「训练反馈」，填写日期和本人短句，如“最近加班没空训练”。点「保存记忆」，查看状态和「查看来源」。可用 Tab、回车操作。刷新后可纠正短句或重新生成索引。
3. 选「单日摘要」或「七日摘要」，以上海日期为截止日。保存后核对已结束训练、饮食覆盖、完整姿态报告的动作提示、本人时间与疲劳反馈。有周期训练时展开来源查看最近六个版本。没有符合条件的事实会提示空窗口。
4. 在首页更正问卷，或更正饮食、训练。刷新记忆页核对旧摘要失效和新版本。统计内容不能直接改写。重试或网络中断时点「重新加载」，先核对提交结果。
5. 待状态为「可检索」，在「AI 助手」问“最近总说没空的原因有哪些”。查看带日期、来源、编号与版本的历史片段。问“上周训练几组”核对实际有效组数。可关闭记忆再重复提问。
6. 单条删除、关闭后清空均需确认。关闭保留列表并清理索引，重新开启会重建保留项。清空不改变开关。删除记忆不会删除原训练、问卷、饮食和已产生的聊天，历史对话可在聊天页单独管理。已有聊天中的记忆回答仍可见，后续聊天上下文和会话摘要排除以「【个人记忆】」开头的助手回答。本人另行输入的聊天文字按原有机制处理。

## 数据与迁移

**MySQL**　仅对获准的隔离库设置 LEFIT_DATABASE_DSN，使用 parseTime=true 和 loc=Asia%2FShanghai。在 backend-go 执行 `go run ./cmd/migrate up`，应用启动前应为 20 且 dirty=false。

- 新增 000020_memories.up.sql 与 down.sql。memory_settings 存用户开关和授权版本。memories 存单个来源的当前修订和可恢复任务。以 (user_id,source,source_id) 唯一约束去重。删除清空正文和周期版本，保留来源键、窗口、状态和版本以防重放。没有新增原图、文件、聊天、日记、伤病明细或原训练反馈的读取。
- 临时实例监听 127.0.0.1:34717。phase17_upgrade 先执行旧版 up 至 19，加入合成用户和已结束训练。用 `go build -o <临时目录>/migrate.exe ./cmd/migrate` 构建同一迁移命令，依次执行 up、down 1、up，输出 20、19、20，dirty 均为 false。原训练仍为 legacy、版本 2、有效 3 组。phase17_blank 及五个专用集成库均从空库安装到 20。
- down 1 会删除记忆和授权两表，只在未写新记忆的隔离副本回退。需要保留数据时停写、备份并验证副本恢复。回退应用可保留增量表，但旧程序不会发失效事件，再次升级前要重建受影响摘要。不可在旧 PG 派生数据仍存在时重置 MySQL 主键并直接复用该 PG 表。

**PostgreSQL**　deploy/compose.yaml 的 pg-init 调用 ai-service/scripts/pg_schema.py up，镜像已复制 migrations。deploy/docker/compose.pg.yaml 仅启动数据库，本地在 ai-service 设置 LEFIT_PG_DSN 后另行执行。已有卷也要运行迁移。

| 命令 | 行为 |
|---|---|
| `uv run python scripts/pg_schema.py up --table-version v1` | 事务内初始化公共 kb_chunks_v1 与独立 personal_memory_v1，重复执行保留数据 |
| `uv run python scripts/pg_schema.py memory-up` | 仅建私有表、索引和行级策略 |
| `uv run python scripts/pg_schema.py memory-down` | 只删除私有派生表及版本标记。原 down 仍只处理指定公共表，不用于回退私有表 |

- 本机无可用的原生 PG 或 Docker 命令。先在 127.0.0.1:34718 用 PGlite 的 PostgreSQL 17.5 对已建公共表运行新版 up。完整回归换到 127.0.0.1:34719 的 PGlite 0.6.3，查询返回 PostgreSQL 19.0 WASM、vector 0.8.7。通过 psycopg 执行真实 SQL 和向量运算。空库 up、memory-down、memory-up、重复 up 通过。再插入公共样本 legacy，memory-down 后 up，仍读到原 chunk_id、版本 1、1024 维。测试使用项目虚拟环境的 python.exe 直接执行脚本。临时服务已关闭，专用 MySQL 目录已移除。
- PG 只存归属、版本、类型、日期和派生的 tsv、dense。主键 (user_id,id)，另有 memory_owner_window 和 memory_terms GIN。先过滤本人及有效版本，再对最多 200 条做精确余弦和全文排名，避免全库近似候选挤掉本人记录。公共库原有 HNSW、GIN 和表版本配置不变。未声称小样本查询会选用 GIN 执行计划。
- 要重置私有表时先停任务和请求，备份，等待在途请求结束。恢复 MySQL 对应版本的 PG 副本，或在 memory-up 后对保留项执行「重新生成」。单独重建空表不会自动修正 MySQL 已标 ready 的状态。生产恢复未实测。

## 接口与字段

沿用 code、error_key、message、data、request_id 和 X-Request-ID。公开请求只取已认证 USER，ADMIN 无权进入。返回 private, no-store。写请求限制 8 KiB，拒绝未知字段和多份 JSON。

| 路径 | 契约 |
|---|---|
| GET /api/v1/memories | enabled、consent、today、items、cleaning。cleaning 是已删除但尚未确认索引清理完成的数量 |
| POST /api/v1/memories | action 和当前 consent 必填，成功返回最新列表。enable、disable、clear 会增加授权版本。save 由来源及日期确定窗口。edit、delete、rebuild 要求本人 id、version |
| POST /internal/v1/users/:id/memories | Go 内部端口，沿用密钥、来源和限流。manifest 返回最多 200 个有效修订。index 只取一个 running 修订，verify 按最多 5 个修订回查 ready 内容 |
| POST /internal/v1/memories/sync | Python 内部端口，校验 X-Internal-Key，接收 user_id、id、version、consent、remove。正文由 Python 反查 Go，成功返回 applied=true |
| POST /internal/v1/chat/stream | 沿用旧 SSE 事件与 general 类型。身份使用 Go 下发的 user_id。MemoryTool.search 是 Python 内部工具，不向浏览器开放任意用户搜索 |

以下为独立请求示例，使用实际返回的授权、编号及版本替换。偏好和反馈的 token 是每次新建生成的 UUID，重发相同请求复用。日、周来源编号为截止日期，禁止客户端指定其他人的来源编号或自填统计。

```json
{"action":"enable","consent":0}
```
```json
{"action":"save","consent":1,"source":"feedback","date":"2026-12-16","token":"24e8b66f-0a85-41b2-9fc8-d45c1847162b","text":"加班时没空训练"}
```
```json
{"action":"save","consent":1,"source":"week","date":"2026-12-16"}
```
```json
{"action":"edit","consent":1,"id":46,"version":1,"text":"出差时没空训练"}
```
```json
{"mode":"verify","refs":[{"id":46,"consent":1,"version":2}]}
```

列表单项示例为合成数据。

```json
{"id":49,"source":"week","source_id":"2026-12-02","date_from":"2026-11-26","date_to":"2026-12-02","content":"完成训练1场，有效3组。饮食有记录1天，其中本人确认完整0天。完整姿态报告1份，动作提示含膝内扣。本人填报没空训练（可用时间为零）1天","cycle_versions":"cycle:3/slot:4/v2","consent":1,"version":1,"dirty":false,"state":"ready","attempts":1}
```

- day 与 week 只汇总授权窗口，week 为截止日及前六个自然日。preference 与 feedback 为本人陈述，限 1–120 字。页面提示勿输入敏感信息。禁止控制字符、含协议分隔符的链接和尖括号。没有自动识别用户主动粘贴的全部敏感文字。无推测写回。
- 版本或授权冲突 409 MEMORY_CONFLICT，满额 409 MEMORY_FULL，无可保存统计 400 MEMORY_EMPTY。非本人记录 404，其他非法输入 400。见[错误码](error-codes.md)。
- 事实变更在问卷、饮食新增更正移日删除、训练结束更正、姿态正常完成的事务内同步清空相关摘要并递增版本。已过期或降级姿态不产生动作提示。直接在库外绕过业务写入不触发此机制。
- 同一来源仅保留最新任务。pending 到 running 使用 SKIP LOCKED 和 90 秒租约，网络请求在事务外进行。失败后间隔 5、10、20、40 秒重试，第五次进入 failed 并每小时再试。重建可手动提前重试。完成按归属、授权、修订、尝试次数和状态回写。ready 可检索，clean 已清理。关闭会暂停检索和新增，只发送必要的清理工作。
- Python 索引前后两次核对 Go 任务。修订替换先清除旧派生数据，即使新向量生成失败也不复用旧内容。PG 按授权和版本有序写入，删除后保留无文本、无向量的版本标记，过期工作无法覆盖。已经发送给外部服务的请求无法撤回。
- 查询示例为 `Query(topic="没空", start="2026-12-01", end="2026-12-16", source="feedback", limit=3)`。主题上限 80 字，日期要求整个来源窗口在范围内，默认 3 条，上限 5 条。jieba 分词，ts_rank_cd 与余弦按 RRF 60 融合，余弦阈值 0.35。向量超时、畸形或不可用时只对已索引的同用户记录做全文匹配。PG 或复核失败明确提示不可用。
- 语义回顾只传短主题和已选摘要给外部向量接口。命中后从 Go 取正文并明确标记历史，不调用生成模型归因。最近按 30 个上海自然日理解，上周按周一至周日查询 Go 日摘要的 recent。精确问法只覆盖已实现的日或七日统计，无法对应的细分问题提示核对明细。显式风险、计划和推荐等请求走原流程。中文分流使用规则，存在未覆盖表达。200 条、30 天和匹配阈值为本阶段工程取值，未经真实召回评估。

## 验收证据

| 检查 | 本轮观察 |
|---|---|
| 默认关闭、跨用户、重复保存、伪造来源 | TestMemoryIsolationMySQL 用两账号相同 token 和主题分别保存加班、出差，交替 manifest 与 verify 只返回本人。无身份和 ADMIN 拒绝，伪造 source_id 返回 400，编辑他人记录 404，旧版本 409，内部无密钥拒绝 |
| 任务中断、重试和退出 | 模拟五次失败后状态 failed，手动重建后恢复。TestMemoryHistoryAndLeaseMySQL 验证过期 running 可重新领取，删除后旧任务取不到内容，旧手填令牌不能恢复。已发两条聊天仍在库，模型上下文仅有普通回答 |
| 统计纠正 | TestSourceCorrectionMySQL 保存单日和七日，验证周期版本、三组、饮食和膝内扣且无原文。更正可用时间 0 → 30，两个窗口立即失效，重建后“没空”消失。删除饮食后同样立即阻断，重建不含饮食。关闭后仍能改问卷，重新开启恢复两项 |
| 双服务与清理 | TestMemoryBridge 使用实际 Go AI 客户端、Gin、FastAPI、内部回查、固定 1024 维 HTTP 向量、嵌入式 PG 和 SSE。A 可查加班，B 不可查。纠正后重建前已不能查旧值，重建后可查出差。关闭后不再显示，仍可查上周训练。最后一轮 MySQL 用户 53、记忆 46、授权 2、版本 3 为 clean，对应 PG 行 tsv 与 dense 均为 NULL |
| 私有检索和公共缓存 | test_memory_pg 对同一编号两位用户交替检索，公共 TTL 缓存命中仍无私人内容，公共 dense 与全文均为空。核对来源、时间过滤，固定向量重复写入、断网全文降级、失败重试、删除与迟到写入。两人的清理行均无来源、时间、词项和向量。另用无登录普通 PG 角色实测，无账号、账号 11、账号 12 可见行数依次为 0、1、0 |
| 路由与鉴权 | test_personal_routing_and_no_shared_cache 检查私人向量客户端无 cache、无密钥拒绝。上周七组走 Go，语义问题走 manifest，两者均未调用分类模型。复核被撤权不返回片段。Redis DB 0 原 checkpoint、DB 1 Go 缓存限流、DB 2 公共检索和向量缓存分工不变 |
| Chromium 1440×960 | 实际 Vue、Vite、Gin、MySQL，登录与刷新为合成身份。首次读取和写入断网后重试、键盘开启保存、来源、纠正、重建、七日摘要三组、删除、关闭、切换账号、刷新、返回和关闭后清空通过。无页面脚本异常和横向溢出。前端另测刷新身份变化时不重放请求 |

## 命令与结果

修改前 Go 运行 `go test ./internal/knowledge/... ./internal/profile/... ./internal/daily ./internal/workout -count=1`，相关包通过，未接专用库的跳过不计通过。Python 运行 `uv run python -m pytest -q -k 'retrieval or postgres or pipeline or go_internal'`，23 通过、4 跳过。前端 `npm.cmd run test` 为 19 文件 79 项通过。

Go 全量设置 LEFIT_DATABASE_DSN 为 phase17_blank，LEFIT_PHASE10_TEST_DSN、LEFIT_PHASE12_TEST_DSN、LEFIT_PHASE13_TEST_DSN、LEFIT_PHASE15_TEST_DSN、LEFIT_PHASE17_TEST_DSN 分别指向隔离实例的 lefit_phaseNN_test。Python 设置 LEFIT_PG_DSN、RUN_REAL_PG_TESTS=1、RUN_MEMORY_PG_TESTS=1。所有涉及表初始化或替换的测试只应在专用空库执行。

| 目录 | 命令 | 结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 通过。另跑 `go test ./... -count=1 -json` 统计顶层 308 通过、15 跳过，含 Redis 10 项、桌面 4 项、双服务 1 项 |
| backend-go | `go test ./internal/memory -v -count=1 -timeout 120s` | 打开双服务和桌面开关后 5 项全部通过，末次双服务 6.36 秒，桌面 5.27 秒 |
| ai-service | `uv run ruff check .` | 通过 |
| ai-service | `uv run python -m pytest --tb=short -rs` | 146 通过、3 跳过。跳过真实检索评估、真实意图评估及 Redis 缓存。包含 4 项原公共 PG 回归 |
| frontend | `npm.cmd run typecheck` | 通过 |
| frontend | `npm.cmd run test` | 19 文件 80 通过 |
| frontend | `npm.cmd run lint` | 修复模板格式后无警告 |
| frontend | `npm.cmd run build` | 1709 模块，记忆 JS 7.67 kB，主 JS 2196.04 kB、gzip 698.41 kB，保留大包警告 |

双服务需 LEFIT_MEMORY_PYTHON 指向 ai-service 虚拟环境解释器，LEFIT_PG_DSN 为回环专用数据库且已迁移。桌面需 LEFIT_MEMORY_DESKTOP=1、NODE_PATH 可解析 playwright、LEFIT_CHROMIUM 指向无头 Chromium，本次为 chromium_headless_shell-1248。测试自动启动回环端口。普通全量命令默认不运行这两项。

本轮解决了 Go 与 uv 缓存访问限制、MySQL 临时路径兼容、原单连接适配器等待、测试预编译语句重名、Ruff 和 Vue 格式问题，并收窄了统计问法。嵌入式连接复用时在独立测试进程之间执行 DEALLOCATE ALL 清除临时会话的同名预编译语句，业务代码未增加此操作。一次组合测试的桌面 Node 进程返回 0xc0000409，未定位原因。独立桌面和同命令组合复跑均通过。

## 文件与复用入口

| 目录 | 新增或修改 |
|---|---|
| backend-go | migrations/000020_memories.up.sql、down.sql，cmd/api/main.go |
| backend-go/internal | memory/{service,worker,router,service_test,bridge_test}.go，memoryqueue/invalidate.go，ai/memory.go，daily/{facts,service}.go，workout/service.go，checkin/repository/repository.go，pose/repository/repository.go，chat/repository/chat_repo.go |
| ai-service | migrations/0002_personal_memory.up.sql、down.sql，scripts/pg_schema.py，app/main.py，app/agents/recall.py，app/api/{routes_chat,routes_memory}.py，app/clients/{go_internal,postgres}.py，app/retrieval/memory.py，tests/{test_chat_stream,test_memory}.py |
| frontend | src/api/memories.ts，src/views/user/MemoryView.vue，src/router/index.ts，src/layouts/UserLayout.vue，src/stores/auth.ts、auth.test.ts，scripts/memory-desktop.cjs |
| 文档 | README.md，docs/architecture.md、data-model.md、error-codes.md、phase-17-acceptance.md |

后续可复用 daily.MemoryWindow、memoryqueue.Invalidate、GoInternalClient.memory_items、MemoryTool.search、Query、Snippet、personal_answer 和前端 memories.ts。新增可变事实来源时要同步覆盖同一事务的失效逻辑。公共知识检索接口不承担个人记忆读取。

**未验证范围**　未使用真实外部模型或向量服务，未验证实际语义准确率、真实 JWT 与刷新 Cookie 流程、Redis、OSS、摄像头、原生 PG 16 和现有 Docker 卷、生产部署、负载及备份恢复。未重跑阶段 14–16 独立浏览器脚本。普通角色的行级策略已验证，部署使用超级用户或 BYPASSRLS 时不能依赖该策略，仍保留 SQL 归属过滤与 Go 二次核验。
