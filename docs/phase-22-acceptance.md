# 阶段 22 验收记录 · 健康授权、照片与第三方数据

2026-12-18，D:\Desktop\LeFit_project。仅阶段 22，未发布，未改真实环境、注册方式、公安备案显示或既有验收历史。无 Git 元数据，以下按文件和运行结果记录。[数据清单及模型白名单](privacy-data-map.md) · [事前评估草案](privacy-impact-assessment.md) · [错误码](error-codes.md)。

## 范围、前提与结论

已查项目 README、阶段 11、14、17、19、20、21 验收和阶段 19 接口。原有注册三项确认、风险提示、记忆 consent 与清空、上传元数据与归属检查、浏览器姿态推理和资源限制继续使用。新增授权修订、受限访问和异步复核，分离生活照与识别。Go、Python、Vue 及迁移需配套。只使用合成账号、回环数据库、本地替身及测试证书。禁止以通过下面测试作为上线或法律审批结论。

|项|状态|预期与实际证据|
|---|---|---|
|22A 决定与隔离|实测通过|两名 USER 和一名 ADMIN，真实 Gin 登录、JWT、MySQL。无授权读档案 403，首次拒绝重复提交修订不变，旧版本 409，开启后 GET 200，无效 PUT 400，撤回后 403。旧 revision 再开 409。提交 user_id 400，管理员 403，B 查不到 A 历史；旧记忆 enable 命令 403。关闭健康同时停止记忆，原文仍在，随后清空成功。无授权饮食汇总 200。|
|22A 浏览器|实测通过|Chromium 1366×844 和 390×844，真实登录与刷新。键盘拒绝、开启、刷新、撤回、返回均符合预期。第二标签页保留旧修订再请求开启，实际 409。模拟历史读取失败后可重新读取，无水平溢出。检查跳过入口、手填及返回。设备目录未在该测试夹具中接通。|
|22A 业务边界|部分仅模拟通过|档案、记忆、饮食、手帐使用真实业务路由。测试夹具中的姿态创建、聊天发送、文件预签终点用无副作用处理器，验证真实中间件先拒绝。姿态、附件分别另测。版本测试使用旧版本请求和旧账号升级，未进行两套运行中服务的滚动切换。|
|22B 模型出站|仅模拟通过|真实 FastAPI、OpenAI 兼容客户端和本地 HTTP 接收器，Go 许可回调和向量写入使用替身。聊天、引用追问、标题、历史摘要、手帐润色、向量各捕获 1 次；预置禁发标记命中 0，正向标记齐全，润色用户数据恰为三字段。缺修订、错用户拒绝。准入后、实际出站前撤回，后续 6 类请求、旧向量重试、视觉和姿态均无新增调用，总数仍为 6。测试未接触真实用户载荷。|
|22B 并发与索引|存储实测通过，模型仅模拟通过|MySQL 实际 worker 领取 retry，暂停上游后撤回 ai，再释放旧响应，状态仍为 pending；下一次仅发 consent=2 的移除，最终 clean。旧修订 SQL 更新行数 0。隔离 PG16 + pgvector 与 Redis 7 专项 13 项通过，含按用户隔离、旧修订屏障、删除与检索。未串联真实公网提供方。|
|22C 图片|浏览器实测通过，OSS 仅模拟通过|真实 Chromium 解码方向 6 的合成 JPEG，36×12 变为 12×36，输出无 EXIF 和位置标记。另用 MySQL 授权、Go 文件服务与内存对象替身确认 12×36 生活照，转存后未见附加位置标记，最终键不同于 STS 键，临时键已删除。错属主、伪类型、超像素、残留 EXIF、生活照转聊天和直接送视觉均拒绝。仅开生活照可制贴纸，餐照签发拒绝，浏览器视觉请求数 0。两段分别验证，未声称已真实上传云端。|
|22C 相机与报告|浏览器实测通过，硬件仅模拟通过|虚拟相机关闭后所有轨道 ended，拒绝后手动录入框可打开。姿态单独运行真实本地模型、虚拟相机、模拟关键点，覆盖拒绝、异常、重试、切后台、停止、路由退出、三动作、刷新、上报失败恢复、导入及返回。检查 6 批 JSON，无图、视频、关键点或 base64；该姿态夹具模拟登录和授权。|
|外部证据|受阻或未测|真实 OSS 权限、生命周期、区域、真实相机与真人精度、生产监控和备份、上游合同与训练开关、真实模型推理、整栈真实外发链路均未测。缺接收方及合同证据，未批准独立提供、训练复用或跨境。|

## 文件与行为变化

- backend-go/migrations/000022_privacy.{up,down}.sql、cmd/api/main.go、internal/privacy/{consent,gate,locations,processors_test}.go、internal/auth/{public,privacy_test}.go、internal/terms/terms.go 实现按登录主体查写、历史、用户行锁、版本和修订、处理方约束、内部鉴权后的复核及定位。决定时间由 MySQL 生成，不以浏览器时间为准。
- Go internal/ai/client.go、chat/{service/stream,repository/chat_repo}.go、profile/service/ai_context.go、pose/{service/comment,repository/repository}.go、journal/{page,polish}.go、checkin/service/{service,token}.go、memory/{router,service,worker,privacy_test}.go 接入快照、去重、写回条件与移除队列。原 memoryqueue 的来源失效及 PG 版本屏障沿用。撤回保留已形成的业务历史。通过授权修订隔离旧润色缓存，以服务器决定时间限定聊天历史和摘要。每次有效决定都会重新划定聊天上下文范围，其他用途发生变化也可能要求重新提问。已发请求不能撤销。
- Go internal/file/{model/file,handler/handler,repository/repository,service/service,service/sticker,service/canonical,service/service_test,service/privacy_test}.go 增加 life_image，STS 仅写随机临时键，确认前按实际图像解码核对格式、尺寸、像素并重新编码，另存不可由原 STS 覆盖的键。前端负责方向，直接提交含 EXIF 的私图被拒绝。原有文件未批量重写。授权后仍需校验对象归属，默认签名不超过 15 分钟。应给 staging/ 设置生命周期，避免删除失败或临时凭证复写造成孤儿。
- ai-service/app/ 下的 privacy.py、main.py、agents/{common,general,evidence,router,pose_report}.py、api/routes_{chat,imaging,journal,memory,pose,support,vision}.py、clients/{go_internal,embeddings,llm,vision}.py、retrieval/search.py 对用户接口和每次实际模型请求复核。个人检索绕开共享缓存，意图图不再创建新检查点。原 retrieval/memory.py 保留向量前后复查和移除屏障。tests/test_privacy.py 单独覆盖许可；原聊天、图像、视觉、手帐、姿态路由测试隔离许可依赖，继续校验内部密钥。
- frontend/src/ 下的 api/{privacy,cleanImage}.ts、types/files.ts、router/index.ts、layouts/UserLayout.vue、views/user/{PrivacyView,MemoryView,ChatView,CheckinView}.vue、components/chat/{ChatComposer,ResourceAsk}.vue、components/checkin/{PhotoPicker,JournalEditor}.vue 与对应测试、components/legal/{LegalArticle,ReviewTerms,RiskNotice}.vue、legal/{site,privacy22}.ts 和 scripts/{privacy,pose}-desktop.cjs。授权前不挂载档案、伤病、每日状态及姿态页面。相机沿用 usePoseCamera 的释放流程。保留首版政策快照。
- 根目录和 deploy 的 .env.example、deploy/compose.yaml 增加 LEFIT_PRIVACY_PROCESSORS。生产环境 prod 或 production 默认仅允许本站健康用途。验证为境内受托并确保排除独立使用后，运营者才可按逗号分隔配置 ai、photo、vision、memory 中对应项。配置不能代替用户同意。开发模式不阻止外部网络，隔离测试必须使用替身或断开云连接。没有开通独立提供或出境的选项。

## 桌面操作与接口

1. 公开注册或旧账号登录，确认缺少的条款。协议和成年版本仍为 2026-12-18，隐私已阅版本为 2026-12-18.22。单独的功能授权默认全部关闭。导航进入 /privacy，可逐项拒绝或开启。拒绝健康后可直接去器械库或饮食页手动录入。旧账号待确认时仍可查撤授权和管理记忆。
2. 开启健康后进入训练档案、今日状态和姿态教练。姿态相机可拒绝，退出或切换释放。另开 AI 才有聊天和点评。仅开照片可在手帐放生活照，另开视觉才可传餐照识别。选择长期记忆需先开启健康与 AI。关闭保留列表，可在 /memories 单删或清空。
3. 两个标签页分别打开授权页，一边撤回，另一边用旧状态操作应冲突。点重新读取状态再选择，不自动重放。历史会话、饮食、记忆可单独管理。其余查阅删除通过隐私政策中的运营者联系入口申请。

公开接口以 /api/v1 为前缀，使用 Bearer、X-Request-ID 和既有 code、error_key、message、data、request_id 封装，个人响应禁止缓存。GET /privacy 取得下列 data 示例。unavailable 为可选项。

    {"version":"2026-12-18.22","revision":0,"allowed":{"health":false,"photo":false,"ai":false,"vision":false,"memory":false}}

POST /privacy 仅收四个字段，action 可为 grant、deny、withdraw。服务端返回更新后的状态。示例中 revision 必须来自刚读取的状态。

    {"purpose":"health","action":"grant","version":"2026-12-18.22","revision":0}

GET /privacy/history 返回本人决定数组，字段为 id、purpose、action、version、decided_at。相同用途的当前相同决定重复提交不追加；状态变化后用旧页面重新开启返回 409。GET /memories 仍可查，旧 POST enable 不再作为授权入口；disable、delete、clear 仍校验 consent。私图预签新增 life_image；旧未确认照片或识别预览可能需要重新选择。内部 GET /internal/v1/privacy/check 仅供鉴权后的 Python 回查，X-Privacy 携带用户与修订，X-Privacy-Need 指定用途，不发给模型。SSE 建流前拒绝返回统一错误，流中沿用 error 终态。

## 复跑与修复

基线与改后在相应目录逐条执行。仅用新建回环实例，DSN 需 parseTime=true 和 loc=Asia%2FShanghai。MySQL 8.0.36 置于 34952，PG16 + vector 为 34953，Redis 7 为 34954。下列环境变量只在测试子进程设置，不读取或输出真实凭证。

~~~powershell
# backend-go，LEFIT_DATABASE_DSN 指向相应隔离库，逐库迁移
go run ./cmd/migrate up
go build ./...
go vet ./...
go test ./... -count=1
# LEFIT_PHASE22_TEST_DSN 指向 phase22_blank
go test ./internal/file/service -run TestPrivateImageMySQL -count=1 -v
# LEFIT_PRIVACY_BROWSER=1，NODE_PATH 含 playwright，LEFIT_CHROMIUM 指向本地 Chromium
go test ./internal/auth -run TestPrivacyMySQL -count=1 -v
# LEFIT_PHASE17_TEST_DSN 指向 lefit_phase17_test
go test ./internal/memory -run TestPrivacy -count=10
# LEFIT_PHASE13_TEST_DSN 指向 lefit_phase13_test，LEFIT_POSE_DESKTOP=1
go test ./internal/workout -run TestPoseDesktop -count=1 -v

# ai-service，先创建 vector 扩展。LEFIT_PG_DSN、LEFIT_AI_REDIS_CACHE_URL 分别指向专用库
# RUN_MEMORY_PG_TESTS 和 RUN_REAL_PG_TESTS 均为 1。真实模型和知识评测保持关闭
uv run ruff check .
uv run python -m pytest

# frontend
npm.cmd run typecheck
npm.cmd run test
npm.cmd run lint
npm.cmd run build

# deploy，$q 为独立合成配置及 localhost 自签测试证书目录
docker compose --env-file "$q/synthetic.env" -p lefit22test config --quiet
docker network create --internal lefit22-edge
foreach ($conf in @('nginx.conf','nginx.https.conf')) {
  docker run --rm --network lefit22-edge -v "$($PWD)/nginx/$($conf):/etc/nginx/nginx.conf:ro" -v "$q/certs:/etc/nginx/certs:ro" nginx:alpine nginx -t
}
docker network rm lefit22-edge
~~~

- 基线 Go 三项成功、Python Ruff 成功和 157 通过 8 跳过、前端四项成功含 88 项测试。改后 Go 三项成功，另跑上述独立集成；未启用其他阶段的全部可选集成。Python Ruff 成功，166 通过 2 跳过。前端四项成功，88 通过，构建仍有较大分块提示。隔离 Compose 配置及两种 Nginx 配置检查通过。
- 修复并复测了新隐私依赖下的润色夹具、旧检查点预期、脚本导入规范、浏览器版本路径和工作区路由切换导致的动作选择等待。两组测试同时首次新增记忆曾触发 uq_memory_source 空隙锁死锁，改为依赖已持有的本人设置行锁，去掉缺失唯一键的额外锁定。新增双用户并发与在途撤回测试各连续 10 次通过。
- 复核外部提供方、风险、依据及留存见两份配套文件。无法证明真实服务商主体、地域、合同适用或真实删除，不作通过标注。

## 数据升级、恢复和接口交接

- 隔离空库 phase22_blank 直接 up 到 22，dirty=false。phase22_upgrade 先迁至 22 再 down 1 至 21，写合成旧账号和一条已索引记忆，再 up。旧 enabled=1、consent=2 变为 0、3，正文长度仍为 7，version=2、state=pending，授权历史为 0。再次 down 1、up 均得到相应 clean 版本。PG 仍使用原表，无新迁移。
- 停写并暂停 worker，备份 MySQL、PG、对象与授权记录，先在副本验证。仅在可丢弃且无新决定的隔离库执行 go run ./cmd/migrate down 1。down 会丢失 privacy_events，不能还原旧开关、索引或已删除的临时对象，也不能让旧客户端安全识别 life_image。已有业务决定时保留新表并向前修复，恢复时先核对撤回记录和待清理队列，禁止以旧应用绕过授权。
- 后续可调用 Go internal/privacy 的 Locate(db,uid) 获取本人存储根计数、对象键、会话线程和记忆编号，Current 读取修订，Change 以 withdraw 撤销单项。调用者须核对本人，不将定位结果写日志。仅交接接口，未开发后续阶段的导出、注销或发布功能。
