# 阶段 21 注册防滥用与服务资源保护

2026-12-18，Windows，依据[共同要求](ai-prompts/compliance.md)和[阶段 21](ai-prompts/21-abuse-prevention.md)。已核对 [README](../README.md)、[阶段 19 验收](phase-19-acceptance.md)、[接口](phase-19-api.md)和[阶段 20 记录](phase-20-acceptance.md)。保留访客注册、三项确认、USER 分配和既有数据。未执行 UI 批次、后续阶段或发布。下文分别标明真实存储、替身和未测部分。

## 改动前基线

对照 configs/config.yaml、config.Load、cmd/api、deploy/compose.yaml 与两份 Nginx。以下为仓库默认值，未读取真实环境文件或推断线上覆盖值。

|入口|计数维度与阈值|成本|拒绝|依赖失败|
|---|---|---|---|---|
|两种网关 API 与聊天|地址 20/s，突发 40|代理连接|429 无等待秒数，1 MiB 外 413|本地共享区|
|注册|IP 3/h|bcrypt 12、用户与确认事务|429|Redis 503|
|登录|IP 5/5 min，超出锁 15 min|查库、验密、会话|429|Redis 503|
|刷新、退出|网关|会话轮换、撤销|无独立预算|数据库错误|
|聊天|用户 20/min，用户并发 2，会话 1，TTL 65 min|模型、SSE、写库|429，并发 409|计数 503、租约 500|
|识图、手帐润色|网关|视觉、文本模型|无独立预算|上游错误或业务降级|
|上传签发、读签名|用户 30/h、300/h，上海日 200 MiB 申报量|STS、存储|429|Redis 503，签发或建行失败退量|
|记忆、反馈|网关，记忆单 worker，90 秒行租约，60 秒调用|SQL、索引|无独立预算|第 5 次后仍按小时重试|
|姿态事件、内部接口|用户会话 60/min、内部共享 600/min|写入或查询|429|Redis 503|

## 地址来源与配置

```text
浏览器 → [可选的受控边缘代理] → Nginx 172.28.0.10 → Go :8080
                               $remote_addr       仅读可信对端的 X-Real-IP
本地直连 → Go :8080                                取 TCP 对端，忽略转发头
AI 172.28.0.11 → Go :8081                          对端 /32 加内部密钥
```

- 单入口下，两种配置均删除 Forwarded、用实际对端覆盖 X-Real-IP 和 X-Forwarded-For，重写协议和请求 ID。网关和 Go 返回同一 ID。网关 TLS 终止时由网关设置 HSTS。普通 API 和 SSE 上游读取超时保持 300 秒，聊天关闭缓冲和缓存，Go 每 15 秒心跳。Compose 仍只发布前端端口，172.28.0.0/16 中仅信上图固定地址。换网段须一起更新静态地址、可信代理和内部 CIDR。检查旧容器占址和宿主路由冲突后再重建。
- 本地 Go 默认无可信代理，内部来源仅回环。来源按 IPv4 或 IPv6 规范化，IPv4 映射地址归一，未合并 IPv6 前缀。Compose 示例是 IPv4 桥接，公网双栈或 NAT 可能只看到出口地址。先用合成流量核对实际对端。多级入口应封住绕过边缘直达源站的路径，在边缘覆盖客户端地址头。仅对实有边缘出口逐条设置 `set_real_ip_from`（含实际 IPv6 来源）及 `real_ip_header X-Real-IP`，保持下游覆盖。若采用受控追加链，再按每一跳的可信范围设置 X-Forwarded-For 和 real_ip_recursive。Go 仍只信 Nginx。参考 [Nginx realip](https://nginx.org/en/docs/http/ngx_http_realip_module.html)。
- Viper 补齐 `rate_limit` 映射，防止默认值掩盖配置未生效。TestBudgetEnv 验证注册 7、哈希并发 3、登录窗口 8 秒及两个精确来源。域名、端口、协议必须与浏览器 Origin 一致，禁止星号、路径及尾斜杠。Compose 用 PUBLIC_ORIGIN，直连用 LEFIT_SERVER_ALLOWED_ORIGINS。CORS 按白名单允许凭证，暴露 Retry-After 与 X-Request-ID。刷新和退出必须携带被允许的 Origin，缺失时检查 Referer，两者均无返回 403。非浏览器客户端也需适配。
- 刷新 Cookie 路径 `/api/v1/auth`，默认不指定 Domain，HttpOnly、SameSite=Lax。None 需要 Secure。prod 或 production 禁止不安全 Cookie。测试 HTTP 仅在回环使用 Secure=false。访问令牌保存在前端内存。刷新重放撤销该用户全部刷新令牌，已签发的访问 JWT 仍受原有效期和账号状态检查约束。管理路由仍经鉴权、ADMIN 角色与原审计，注册不能自选角色。未改云端 RAM 策略。

## 实施后的默认预算

以下次数为尝试次数。用户与全局窗口、活动租约在同一次 Acquire 中先检查再写入。登录组合、哈希与业务校验分层计数，后层拒绝不会返还前层尝试。Redis 使用单机 Lua、过期分值和唯一令牌，释放用独立 2 秒清理上下文，重复释放无效，进程退出靠 TTL 回收。无进程内无限等待队列。

|入口|个人或来源 / 全局|活动上限与异常行为|
|---|---|---|
|网关|每地址 20/s，突发 40|超额 429，建议 3 秒后再试。超过 1 MiB 为 413|
|公开注册|每地址 3/h / 30/min|8 KiB，字段和版本先于哈希。重复提交仍计次。冲突统一 409/1017|
|登录|每地址 30/5 min / 120/min，地址与去空格转小写标识组合 5/5 min|组合超限锁 15 min，至少覆盖当前窗口剩余时间，锁内请求不续锁。不同来源不共用账号锁。失败统一 401/1002，未知标识亦执行校验|
|两类密码操作共享|60/min|并发 2，租约 60 秒。默认 bcrypt 成本 12。密码上限依据 [Go bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt) 按 UTF-8 72 字节执行|
|刷新|每地址 60/min / 300/min|退出保留，不占密码预算|
|新会话、消息|12/120 每分钟、20/80 每分钟|新会话并发 1/6。生成会话 1、用户 2、全局 8。上游最长 5 分钟，写截止 315 秒，租约默认 65 分钟，配置至少 6 分钟|
|识图、手帐润色|6/60、4/40 每分钟|并发 1/4、1/3，请求上下文 75 秒，润色另有 12 秒上限。手填仍可用|
|签发上传、读签名|30/300、300/3000 每小时|两者分别并发 4/16，60 秒上下文。申报量用户 200 MiB、全局 2048 MiB，上海日切，分次原子预留。全局拒绝退个人，签发或建行失败按原日期退两层|
|文件确认、贴纸提交及重试|30/300、12/120 每分钟|并发 1/8、1/6。原贴纸任务日限额和 worker 保留|
|记忆写入及索引|各 12/120 每分钟，含手动 feedback|禁用、清空、删除仍可直接提交。索引并发 1/2，60 秒调用、90 秒 SQL 租约，配额不足延后，Redis 错误延后 30 秒，不消耗任务失败次数|
|训练动作含结束反馈|90/900 每分钟|控制写频率。当前无独立公众投诉接口，未新增后续功能|
|姿态事件、内部接口|原 60/用户会话/min、600/共享/min|保持已有保护|

认证使用以 JWT 密钥作 HMAC、独立用途前缀、截断至 128 位的摘要。地址键有过期窗口，登录组合只在来源与全局检查通过后创建。默认每分钟最多新增 120 个组合窗口，每个最多 5 个成员，锁也受全局入口及 TTL 约束。注册每分钟最多 30 个新地址窗口。窗口是行为预算，不限制总人数。Redis 业务键仍含用于隔离的数值 ID，应限制访问。网关访问日志仅保留方法、状态、字节及请求 ID，Go 访问日志使用路由模板，移除地址与用户 ID。业务审计与授权记录沿用原用途，不能据此推定所有日志完成脱敏或法定留存。

普通索引失败退避 5、10、20、40 秒，第五次失败暂停该版本，需用户重建或源记录变化。删除及停用后的清理持续低频重试，五次后每小时，仍受任务预算。异常未成功释放的容量可能持续到到期。Redis 不可用时受保护请求返回 503，客户端不自动重投。

## 21A 匿名注册与恢复

**实测通过**。前置为已迁移隔离 MySQL、空闲 Redis 与 TestAbuseMySQL 的合成账号，使用真实 Gin、bcrypt 最低测试成本、JWT 和事务。窗口评分用可控时钟，锁过期用 Redis 实时时钟。文件见下方 auth、config、middleware、ratelimit 清单。

|预期|实测证据|
|---|---|
|拒绝发生在哈希前，错误不写库|先占满两个哈希名额，注册 429。8193 字节 413、非法 UTF-8 400、25 个三字节字符 400。关闭 Redis 客户端后 503|
|同出口可注册多人，重复不新增，窗口后恢复|测试 3 次/60 秒。A 200、原样重复 409、B 200、C 429。伪造两个地址头不改变计数。Retry-After 从 60 降到 1，第 60 秒 C 200。IPv6 来源 D 独立 200。可信代理代传相同来源与直连共享预算，最后 429|
|行数与调用次数可核实|管理员另建前按唯一前缀查 users=4、user_confirmations=12。单跑覆盖计数中 password.Hash 入口 8 次，含启动生成占位哈希 1 次、注册成功 4 次和冲突 3 次。Verify 7 次，含不存在的账号。额外 ADMIN 夹具直接生成测试哈希，不在包装函数计数内。注册与登录未接模型，模型出站 0|
|避免单凭账号锁人|组合 2 次/秒，错误和大小写、空格变体均 401，随后正确密码 429。同出口 B 200，另一个来源 A 200，锁与窗口结束原来源 A 恢复 200。阶段 20 事务注入失败后重试、确认版本、越权和禁用回归通过|

## 21B 并发、故障与隔离

- **实测通过**。TestConcurrentBudgets 对真实 Redis 发起 32 路本地竞争，3 个并发名额恰好放行 3 次。取消后重复释放，窗口总量 4 的第 4 次成功、第 5 次拒绝。旧租约过期后释放不覆盖新持有者的测试通过。
- **实测通过**。TestAbuseMySQL 校验 Secure、HttpOnly、Lax 和路径。普通 USER 请求 admin/ping 为 403，真实 ADMIN 为 200。缺来源、错误来源各 403。刷新 200，旧 Cookie 重放 401，新 Cookie 再用 401。查 refresh_tokens 未撤销行 0。
- **真实 Redis，业务调用仅模拟通过**。TestResourceBudgets 识图、润色、聊天各用用户 1、全局 2 的测试策略，四次依次 200/429/200/429，处理器只进入两次。拒绝为 JSON，未写 SSE。超时替身连续两次到期均能入场，关闭客户端后 503。TestTimeoutReleasesStream 首次准备写两行模拟消息，同会话再发遭拒，模型替身 0 次，首个请求执行 1 次并只发一个 error 终态，随后可再次准备。原有取消、写失败与已完成消息重放回归通过。
- **真实 Redis，STS 与文件库仅模拟通过**。TestFileGlobalDailyRedis 使用 100 字节全局预算。首次签发故障退款，重试 60 成功。另一人再申请 60 被拒，未调用签发替身，模拟库 1 行，Redis 个人预留退至 0、全局 60，次日成功。
- **MySQL 与 Redis 实测通过，索引出站仅模拟通过**。TestIndexBudgetMySQL 写 feedback 后第二次返回 429，仅存 1 行。首次同步替身 1 次，再次超限延后，attempts=0。置为五次失败再调度无新增调用，停用后第 2 次调用为删除。文件见下方 cmd/api、chat、memory、file、platform/ratelimit。

## 21C 网关和浏览器

**实测通过，代理上游使用回显替身**。deploy 下单独生成必需变量占位文件，未输出展开的密钥。Docker 内部测试网络 lefit21-edge，自签 localhost 证书，未发布测试代理端口。HTTP 和 HTTPS 均通过 nginx -t。分别向两个入口的注册、登录、刷新、签发、聊天消息路径发出合成 POST，使用测试地址头，10 组均返回真实回环对端、被覆盖的两个地址头、空 Forwarded、正确协议与 32 位请求 ID。聊天额外收到 X-Accel-Buffering=no。上游 429 的 Retry-After=7 在 HTTP/1.1 和 HTTP/2 均保留。各在测试容器本地用 60 次短请求触发网关 429，均返回建议等待 3 秒。未对公网发流量，未测真实多级代理或整栈 SSE 长连接。

**浏览器认证实测通过，聊天与追问仅模拟通过**。Chromium headless 在 1366×844 与 390×844 分别运行。Vue、Vite、Gin、MySQL、Redis 使用隔离实例，聊天会话、周历和限流响应由脚本提供，未启用的业务返回测试 503。脚本见 `frontend/scripts/abuse-desktop.cjs`，最终 Go 用例 35.66 秒。首轮首页替身返回的空列表与页面契约不符，页面错误与外部尝试合计 1。改为显式拒绝未启用接口后，两种宽度均为页面错误 0、外部请求尝试 0。未做全机抓包。

1. 从登录打开注册，后退检查回到登录，再入注册。填合成数据，空格勾选三项。脚本用无效请求先占用 1 次/5 秒测试窗口。双击只新增一次请求。注册依次 400、429、200，限流时显示秒数且按钮禁用。刷新后剩余时间恢复，密码为空。重新填写和确认，倒计时结束不自行提交，按 Enter 成功。最后一轮按测试前缀查库恰为 2 个账号；含调试轮次累计 7 个浏览器账号、21 条确认。
2. 登录错误一次后立即用正确密码尝试，看到 401、429，等待后手动登录 200。进入首页再重载到聊天页，可通过 Cookie 续期。网页存储未发现 JWT 格式值。只为倒计时增加同标签页截止时间，不保存密码或请求正文。
3. 在 AI 助手按 Enter，开流前返回 429。倒计时按钮禁用，问题保留，恢复后 POST 仍为 1 次。打开训练周历的「追问 AI」，双击发送只创建 1 个替身会话，消息请求 1 次，未自动重发。页面刷新后未保存的聊天输入可能丢失。注册草稿按阶段 20 规则暂存。

## 复跑命令与结果

前置为已安装项目依赖及专用回环 MySQL 8.0.36、Redis 7。独立空实例上创建 phase21_blank 和下列 7 个专项库。不要把命令指向日常环境。浏览器另需 NODE_PATH 含 playwright、LEFIT_CHROMIUM 指向匹配的 chrome-headless-shell.exe，34942 空闲。清除其他专项和真实评测开关。未读取或改写真实 .env。

**改前**，backend-go 中运行 `go test ./internal/auth/... ./internal/middleware ./internal/platform/... ./internal/chat/... ./internal/checkin/... ./internal/file/... ./internal/journal ./internal/memory -count=1` 返回 0，未设置专项连接。frontend 中 `npm.cmd run test` 为 22 文件 87 项通过。

**改后实测通过**，8 个空库迁移均 21、dirty=false。未改迁移、数据结构或 Python，PG v1 维持原状，无升级或降级脚本。Go build、vet、test 各退出 0，33 个测试包。JSON 复跑顶层 332 通过，7 跳过。跳过 TestMemoryBridge、TestAgentsDesktop、TestJournalDesktop、TestMemoryDesktop、TestDailyDesktop、TestCycleDesktop、TestPoseDesktop，依赖旧专项开关或额外服务。未把这些用例计作通过。前端四项退出 0，22 文件 88 项通过，主包 2223.74 kB，gzip 714.28 kB，大包警告保留。按涉及模块执行，未跑 Python 或 PG 套件。

```powershell
# backend-go
$prefix = 'root@tcp(127.0.0.1:34940)'
$env:LEFIT_REDIS_URL = 'redis://127.0.0.1:34941/1'
foreach ($n in 10,12,13,15,17,20,21) {
  $env:LEFIT_DATABASE_DSN = "$prefix/lefit_phase$($n)_test?parseTime=true&loc=Asia%2FShanghai"
  Set-Item "env:LEFIT_PHASE$($n)_TEST_DSN" $env:LEFIT_DATABASE_DSN
  go run ./cmd/migrate up
  if ($LASTEXITCODE) { throw '迁移失败' }
}
$env:LEFIT_DATABASE_DSN = "$prefix/phase21_blank?parseTime=true&loc=Asia%2FShanghai"
go run ./cmd/migrate up
# 首次按阶段 19 的 SQL 在 phase21_blank 插入一行 fixture 供旧文件和姿态测试使用
go build ./...
go vet ./...
go test ./... -count=1
go test ./... -count=1 -json
go test '-coverpkg=./internal/auth/password' '-covermode=count' "-coverprofile=$env:TEMP/hash21.out" -run TestAbuseMySQL -count=1 ./internal/auth
$env:LEFIT_ABUSE_BROWSER='1'
go test ./internal/auth -run TestAbuseMySQL -count=1 -v -timeout 150s
# frontend
Set-Location ../frontend
npm.cmd run typecheck
npm.cmd run test
npm.cmd run lint
npm.cmd run build
```

```powershell
# deploy，$q 指向隔离目录，含 synthetic.env 与 certs/fullchain.pem、certs/privkey.pem
docker compose --env-file "$q/synthetic.env" -p lefit21test config --quiet
docker network create --internal lefit21-edge
foreach ($conf in 'nginx.conf','nginx.https.conf') {
  docker run --rm --network lefit21-edge -v "$($PWD)/nginx/$($conf):/etc/nginx/nginx.conf:ro" -v "$q/certs:/etc/nginx/certs:ro" nginx:alpine nginx -t
}
```

代理复验时在同一内部网络将回显服务设别名 backend-go，监听 8080，返回上文列出的地址头、协议、缓冲头及请求 ID。按同样挂载启动两个 nginx:alpine 容器。容器内 curl 访问本容器回环 HTTP 或 HTTPS，自签证书只用于该网络。仅在隔离容器内复验网关突发。测试结束停掉本次容器并移除该网络。

## 契约、误伤处理与回退

沿用 `/api/v1`、X-Request-ID 与[错误码表](error-codes.md)。先读 `GET /public/site`，核对协议版本。`POST /auth/register` 示例使用测试占位，确认字段只在用户逐项完成后发送。

```json
{"username":"sample-user","email":"sample@example.invalid","password":"<隔离测试输入>","confirmations":{"terms":"2026-12-18","privacy":"2026-12-18","adult":"2026-12-18"}}
```

`POST /auth/login` 仍用 `usernameOrEmail` 和 `password`。失败不指出账号是否存在。限流示例为 HTTP 429，响应头 `Retry-After: 60`，`X-Request-ID: example-21`。错误响应体示例为

```json
{"code":1012,"error_key":"AUTH_REGISTER_RATE_LIMITED","message":"注册请求过于频繁，请稍后再试","data":null,"request_id":"example-21"}
```

- 429 为建议等待，其他用户也可能抢先使用名额。注册或消息不自动重发。网络不明时先尝试登录或查消息历史。401 仅保留原令牌失效续期机制，注册登录排除自动重试，流式续期重用 message_id。并发超限从 409 改 429，旧客户端需识别 2015。聊天开始后仅发已有 SSE 终态，不再改 HTTP 状态。
- 同一出口受限时先等待，核对网关是否将整站压成同一地址。按路由、状态、错误码、耗时及请求 ID 排查。先观察正常共享网络的拒绝率、CPU、模型并发、索引积压及上传申报量。bcrypt 先限 2 路以适配小型主机，组合限额保留 5 次，来源给多人留出 30 次。默认全局倍数 10 用于限制单机同时承担的业务量，并非容量测试结论。按实际峰值逐项调整，不封长期 IP、不限制人数、不新增手机号、指纹、邀请码或第三方挑战。
- 两份环境示例、configs/config.yaml 与 Compose 同步。`LEFIT_RATE_LIMIT_` 后接 REGISTER_ATTEMPTS、REGISTER_WINDOW、LOGIN_IP_ATTEMPTS、LOGIN_ATTEMPTS、LOGIN_WINDOW、LOGIN_LOCK、HASH_PER_MINUTE、HASH_CONCURRENCY、CHAT_CONCURRENCY 等。全局注册、登录、聊天分别设 *_GLOBAL_PER_MINUTE。GLOBAL_MULTIPLIER 影响识图、润色、记忆、签发等。文件日额调整 LEFIT_FILE_DAILY_QUOTA_MB 和 LEFIT_FILE_GLOBAL_DAILY_QUOTA_MB。时窗可设注册 1 秒到 24 小时，登录窗口和组合锁 1 秒到 1 小时。非正值回填默认。固定路由预算见 cmd/api/resources.go 和 auth/handler/protection.go。调整后先用隔离配置复跑，再由运维按流程重启。窗口计分变化需等待原 TTL 消退。
- 503 先恢复 Redis 连接、容量和时钟，再少量重试。检查队列是否恢复，不要清空共享 Redis。回退优先还原参数，必要时先排空 SSE 和 worker，再成套恢复已备份的 Go、前端、代理及 Compose。旧版租约和新键不共享，混跑可能超发。回退会失去新预算与来源收紧，部分窗口重置。无需回滚 MySQL，不执行 down。清理临时测试资源前核对专用名称。
- 可复用接口为 `ratelimit.Resource.Take`、`Limiter.Acquire` 和 `middleware.ResourceLimits`。后续新增入口应在鉴权和归属检查基础上分配独立作用域、用户及全局预算，异步消费者单独核算并释放。阶段 21 未实现未来投诉、导出、注销或其他下一阶段业务。

**未测与边界**。未调用真实 OSS、STS、模型、云资源、生产账号或生产证书。日额按签发申报大小计算，无法替代存储桶权限、实际用量及账单核验。Redis 失联、进程异常、地址轮换、代理共享、恶意分散来源仍可能造成误伤或绕过。未实测高压容量、跨机故障恢复、公网 IPv6、多层 CDN、生产合法性或供应商协议。限流数值均为工程建议。结合[个人信息保护法](https://www.cac.gov.cn/2021-08/20/c_1631050028355286.htm)及[网络数据安全管理条例](https://www.cac.gov.cn/2024-09/30/c_1729384452307680.htm)核对最小化范围，安全日志与应急按[网络安全法](https://www.cac.gov.cn/2025-12/29/c_1768735112911946.htm)及[国家网络安全事件报告管理办法](https://www.cac.gov.cn/2025-09/15/c_1759583017717009.htm)另核适用主体与实际运营安排。本次不作合规保证。

## 文件核对

根目录无 Git。下表为 SHA-256 前 10 位，本验收文档自身新增，未列自摘要。configs/config.yaml 未纳入初始散列，改前信任回环转发及私网内部 CIDR，改后默认直连、内部仅回环，新增预算和本地来源。其余修改按前后清单核对。

|文件|改前|改后|
|---|---|---|
|`.env.example`|2CF7FDCEBA|1F536429F0|
|`backend-go/cmd/api/main.go`|FF68A47CD1|CBD9089E48|
|`backend-go/cmd/api/resources_test.go`|新增|1CEC8C9246|
|`backend-go/cmd/api/resources.go`|新增|5CE118FF08|
|`backend-go/configs/config.yaml`|未采集，见基线|256F8A7ABC|
|`backend-go/internal/auth/abuse_test.go`|新增|DAC8AA916F|
|`backend-go/internal/auth/handler/handler_test.go`|753D1D33B1|D781BFDC20|
|`backend-go/internal/auth/handler/handler.go`|3F714612E0|EBDB6BE8A5|
|`backend-go/internal/auth/handler/protection.go`|新增|43D2DCA988|
|`backend-go/internal/auth/router.go`|D6F24FAD01|1B0BDE7045|
|`backend-go/internal/auth/service/service_test.go`|43B5A22D63|9CAB5129EB|
|`backend-go/internal/auth/service/service.go`|08BD5D745B|5D06E3747C|
|`backend-go/internal/chat/handler/stream.go`|9084B52EED|EA5FAEB623|
|`backend-go/internal/chat/limiter/limiter.go`|E5B5CE04A1|D85E1C210C|
|`backend-go/internal/chat/service/stream_test.go`|DA31328802|8FD25AE0B8|
|`backend-go/internal/chat/service/stream.go`|CBD6323C4D|5AAF3870FE|
|`backend-go/internal/common/apperr/apperr.go`|5966DA4F75|CF4722FFD5|
|`backend-go/internal/file/service/limits_test.go`|4A24555D0C|B197C66506|
|`backend-go/internal/file/service/service.go`|9ABA4ACF97|5C34CB78BA|
|`backend-go/internal/memory/router.go`|C6911BED05|C0E64040F9|
|`backend-go/internal/memory/service_test.go`|E53D725A73|F89530BCE5|
|`backend-go/internal/memory/service.go`|76B305531C|AA573E6267|
|`backend-go/internal/memory/worker.go`|1849F85BA5|E5E4E27591|
|`backend-go/internal/middleware/logger.go`|C1F7074EED|509DC1DCEB|
|`backend-go/internal/middleware/ratelimit.go`|F00CE74CF5|D63C7FFF49|
|`backend-go/internal/middleware/security_test.go`|9F34104174|C5EA5151DB|
|`backend-go/internal/middleware/security.go`|25173B0B14|A43F3D7CCC|
|`backend-go/internal/platform/config/config_test.go`|F45B371156|78895C3210|
|`backend-go/internal/platform/config/config.go`|2436EAB757|D1CB9B51EC|
|`backend-go/internal/platform/ratelimit/budget.go`|新增|9062927768|
|`backend-go/internal/platform/ratelimit/limiter_test.go`|F2780F7FFE|E15D9240E3|
|`backend-go/internal/platform/ratelimit/limiter.go`|D4A4669671|465F88A222|
|`deploy/.env.example`|BBE445F51B|F92E90A27E|
|`deploy/compose.yaml`|6667C65AB9|52B718FF7D|
|`deploy/nginx/nginx.conf`|E81CB605F7|362D545701|
|`deploy/nginx/nginx.https.conf`|8059171653|E597705221|
|`docs/error-codes.md`|BD59B85DA4|89E82910DB|
|`frontend/scripts/abuse-desktop.cjs`|新增|0A51344540|
|`frontend/src/api/chatStream.test.ts`|23D23AA469|F09BDC4EA1|
|`frontend/src/api/chatStream.ts`|CA258B9D19|6FB4A08DF8|
|`frontend/src/api/errors.ts`|D391FEE3A6|A7B258959D|
|`frontend/src/api/http.ts`|2F3D4E83DE|1AF0822C17|
|`frontend/src/components/chat/ResourceAsk.vue`|644CAE8FE1|808D0277F8|
|`frontend/src/composables/useCooldown.ts`|新增|0A04878FB2|
|`frontend/src/views/auth/LoginView.vue`|75CA5BB359|C3C736C78A|
|`frontend/src/views/auth/RegisterView.vue`|6AC91E7438|35C80B2D1F|
|`frontend/src/views/user/ChatView.vue`|986EE3EA80|DF5879CDDA|
|`README.md`|105DC1FF80|9D5111839A|
