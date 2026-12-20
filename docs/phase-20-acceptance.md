# 阶段 20 验收记录 · 公开注册、备案页脚与免责声明

2026-12-18，Windows 中文环境。依据[任务书](ai-prompts/20-public-terms.md)和[共同要求](ai-prompts/compliance.md)，接续[阶段 19](phase-19-acceptance.md)及其[接口](phase-19-api.md)。本轮仅实现阶段 20。使用合成身份和隔离资源，未修改真实环境文件、办理备案、上传资料或发布。

**结论**　公开注册、确认事务、旧用户复核和匿名阅读在隔离环境实测通过。站点资料用合成值验证。业务提示在实际 Vue 页面验证，部分页面数据来自测试替身。真实联系方式、备案展示和正式运营条件仍待核实。

## 20A　匿名阅读与公开注册

**前置**　现状为独立 `/login` 和 `/register`。访客访问 `/` 转登录，登录页「立即注册」可达。没有另一个访客注册弹窗。原注册只接收用户名、邮箱和密码，Go 已在事务内分配 USER。沿用已有认证、限流和错误封装。文件见下方清单的 auth、user、terms、RegisterView、legal、router、stores 和类型定义。

| 操作与预期 | 判定及证据 |
|---|---|
| 从页脚打开法律与帮助，未登录可直达、刷新及复看五份文件 | **实测通过**。Chromium 在 390 像素宽逐份访问 `/legal/{terms,privacy,sensitive,ai,safety}`，刷新检查正文，再访问各自的 `/2026-12-18` 快照，页面未横向溢出。首版没有更早版本。未知快照显示未找到。法律页跳过自动续期，避免新标签干扰原表单或登录 Cookie |
| 注册页默认不选。打开服务协议、Esc 返回，后退及刷新能安全恢复 | **实测通过**。关闭弹窗密码仍在内存。跳转政策页再后退恢复用户名，重载恢复邮箱，密码为空。检查网页存储、URL 和 history.state 均无合成密码。仅在 sessionStorage 暂存用户名、邮箱和时间，恢复窗口为 30 分钟。可清除草稿，成功后移除。浏览器禁用存储时跨刷新恢复不可用 |
| 无邀请、手机号、证件或额外生日，自主确认后可注册 | **实测通过**。脚本第一次发往真实 Gin 的请求将 terms 改为 previous，触发 409，重新读取配置后 3 项均未勾选。键盘再次逐项确认，第二次提交注册成功，返回登录并登录到首页。未注册健康、AI 外发或记忆授权。独立复跑累计 6 个带 web 后缀的合成新用户，USER 中确认数量异常为 0 |
| 缺项、直接请求、角色伪造、故障、重复注册不留半成品 | **实测通过**。TestTermsMySQL 直接不传 confirmations 及逐项漏选得到 400/1014，逐项过期为 409/1015。在 GORM 最后写入 user_confirmations 前注入错误返回 500，按用户名查 users 为 0。恢复后同名成功，冒传 ADMIN 仍为 USER，存储为 1 条角色关系、3 条带时间的确认，重复注册 409。原有哈希、重复邮箱、登录及续期测试通过 |

## 20B　公开配置和部署

**前置**　按 [README](../README.md#阶段-20--公开注册和站点资料) 注入后端配置。配置键见两个 .env.example、compose.yaml 和 platform/config。启动日志逐项报告必填公开项缺失或格式错误，仅写字段名。公安三项全部留空时保持静默。配置不齐不会关闭注册。修改配置后重启服务并刷新验证。

| 操作与预期 | 判定及证据 |
|---|---|
| 匿名 `GET /api/v1/public/site` 只读且仅返回白名单 | **实测通过，合成配置**。TestSiteEnvironment 验证环境绑定。TestPublicAllowlist 检查缺项日志、HTML 和邮箱参数拒绝。TestTermsMySQL 及浏览器检查 data 键恰为 operator、email、icp、versions 和可选 public_security_record，响应带 X-Request-ID。静态代码只构造公开结构，无配置对象透传，页面文本检查未见私密配置字段。无 HTML 注入或远程脚本 |
| 访客、登录、注册、首页可查 ICP，公安配置缺失或危险时整组消失 | **实测通过，合成配置**。浏览器检查页脚中央 ICP 链接目标精确为 https://beian.miit.gov.cn/ ，登录、注册和用户首页均可见。完整公安对象核对固定查询地址和本地图标解码。Go 测试拒绝缺 URL、脚本、仿冒域、用户信息段、附加参数、编号错配和远程图标。浏览器对缺对象和恶意 URL 的替身响应验证图标、链接和文字数量均为 0。仅检查链接目标，未访问外部备案系统 |
| 配置失败可恢复 | **仅模拟通过**。拦截首次配置访问使其断网，页脚点「重试加载」恢复。Vitest 验证版本不匹配禁止确认，恢复当前版本可继续。正式信息缺失不能靠重试补齐 |
| Compose、HTTP 和 HTTPS 配置可解析 | **实测通过**。在 deploy 逐项填充独立临时文件中的必需占位值，`docker compose --env-file <隔离文件> -p lefit20test config --quiet` 返回 0。Docker 内部网络 lefit20-conf-check 中，两次运行 `docker run --rm --network lefit20-conf-check -v <配置>:/etc/nginx/nginx.conf:ro -v <测试证书目录>:/etc/nginx/certs:ro nginx:alpine nginx -t`。nginx.conf 与 nginx.https.conf 均 syntax is ok、test is successful。证书为一次性 localhost 自签，未验证生产证书或实际代理流量 |

## 20C　版本、拒绝及操作前提示

**前置**　TestTermsMySQL 建立两个 USER 和一个 ADMIN，经真实密码登录签发 JWT。浏览器另建缺三项、仅旧隐私版本和全新用户，使用真实登录、刷新 Cookie 与退出。测试服务器注册实际中间件、账号、记忆、训练概览和姿态路由。并未启动整个生产栈。

- **实测通过**。A 可访问业务，B 无记录时业务 409、本人信息 200。匿名补确认 401，ADMIN 补确认 403。A 冒传 B 的 ID 后 B 仍缺 3 项。B 空提交 400，重复有效提交后仅 3 行。将测试用户单项版本置为 previous，业务重新返回 409，旧版本被拒，确认 privacy 后保留历史共 4 行。管理员禁用 B 后，B 持原令牌访问及确认均为 403，A 仍为 204。操作的是测试库。
- **实测通过**。旧用户登录可查看变化、政策及联系入口，可查看记忆和清空，待确认时新增授权被拒绝。浏览器拒绝退出后重登仍有 3 个未选框。只过期隐私者仅 1 项。分别确认、刷新、退出，SQL 验证两人缺项均为空。保留现有删除接口，记忆 POST 只允许 disable、clear、delete。直接验证了 clear 和 enable 的拒绝，未逐一复跑有内容的旧账号删除场景。
- **实测通过，部分业务仅模拟通过**。统一文案在 `frontend/src/components/legal/RiskNotice.vue`，全文在 `/legal/safety`。以下均为提交、采纳或开启前的实际页面局部截图。Tab 和 Shift+Tab 返回链接，检查焦点、提示边界及目标控件中心命中，Enter 在新页打开全文。虚拟相机开启后提示退出取景区，实际点击暂停并关闭。饮食选图后取消，文件预签名请求为 0。浏览器外部网络请求尝试 0、未捕获页面错误 0。服务端使用本地 MySQL，测试路由未接入外部 SDK。没有全机网络抓包。
- 桌面 1366×900、手机宽度 390×844、缩放模拟 683×600 CSS 像素且 DPR 2。缩放为 Chromium 设备指标模拟，未操作系统显示设置。聊天计划、周历提案、识别及文件预览使用替身，其他未启用的业务接口可返回测试 503。截图只验证提示和控件，营养汇总已遮挡，无真实聊天、照片、健康记录或签名链接。真人相机、识别质量、模型输出与实际上传均**未测**。

| 操作前时点 | 组件或页面 | 桌面 | 窄屏 | 缩放模拟 |
|---|---|---|---|---|
| 聊天输入前，AI 建议及私密资料 | ChatComposer | [查看](phase-20/desktop-chat.png) | [查看](phase-20/narrow-chat.png) | [查看](phase-20/zoom-chat.png) |
| 周历提案弹窗追问前，AI 建议及私密资料 | ResourceAsk | [查看](phase-20/desktop-ask.png) | [查看](phase-20/narrow-ask.png) | [查看](phase-20/zoom-ask.png) |
| 生成计划采纳前，动作与负荷 | TrainingPlanCard | [查看](phase-20/desktop-plan.png) | [查看](phase-20/narrow-plan.png) | [查看](phase-20/zoom-plan.png) |
| 今日训练开始前，环境与中止条件 | WorkoutView | [查看](phase-20/desktop-training.png) | [查看](phase-20/narrow-training.png) | [查看](phase-20/zoom-training.png) |
| 周历按当前版本开始前，环境与中止条件 | CycleView | [查看](phase-20/desktop-cycle.png) | [查看](phase-20/narrow-cycle.png) | [查看](phase-20/zoom-cycle.png) |
| 姿态教练开始动作前，环境与中止条件 | PoseHomeView | [查看](phase-20/desktop-pose.png) | [查看](phase-20/narrow-pose.png) | [查看](phase-20/zoom-pose.png) |
| 按开启相机前，机位、评分和手填 | PoseSessionView | [查看](phase-20/desktop-camera.png) | [查看](phase-20/narrow-camera.png) | [查看](phase-20/zoom-camera.png) |
| 饮食拍摄前，避开人脸与手填 | CheckinView | [查看](phase-20/desktop-photo.png) | [查看](phase-20/narrow-photo.png) | [查看](phase-20/zoom-photo.png) |
| 选图后确认上传前，识别与取消 | PhotoPicker | [查看](phase-20/desktop-upload.png) | [查看](phase-20/narrow-upload.png) | [查看](phase-20/zoom-upload.png) |
| 饮食识别结果确认前，估算、过敏原和用药 | CheckinConfirmView | [查看](phase-20/desktop-result.png) | [查看](phase-20/narrow-result.png) | [查看](phase-20/zoom-result.png) |

## 接口交接

前缀 `/api/v1`。继续使用 `{code,error_key,message,data,request_id}` 和 X-Request-ID。以下只列 data 或请求体，密码占位需替换为隔离测试输入。现行必需版本由 Go `terms.Current()` 提供，前端只在与所载文档一致时启用确认。

```json
{"operator":"","email":"","icp":"","versions":{"terms":"2026-12-18","privacy":"2026-12-18","adult":"2026-12-18"}}
```

公安预留对象只含 `number`、`url`、`icon`。Go 按完整值校验，Vue 复查，固定域名、路径、同号及本地图标。`POST /auth/register` 示例为

```json
{"username":"synthetic-user","email":"synthetic@example.invalid","password":"<隔离测试口令>","confirmations":{"terms":"2026-12-18","privacy":"2026-12-18","adult":"2026-12-18"}}
```

每个键的存在表示本人完成相应操作，分别为协议同意、隐私告知已阅、成年自述。用户 ID、角色、时间均由服务端确定。不会证明用户实际阅读、年龄或实名。旧客户端缺必要字段无法注册。登录或续期在 `data.user.pending_confirmations` 返回缺少的键与版本，已完成时省略。本人带 Bearer 调用 `POST /users/me/confirmations`，例如 `{"confirmations":{"privacy":"2026-12-18"}}`。只写缺项，重复不改首个时间。未完成确认仍可退出、看政策及行使保留的权利。

[错误码](error-codes.md) 1001 为类型或字段错误，1014 为缺项，1015 为版本冲突或待确认。重新取得站点版本、本人待确认项并阅读变化后手动确认，业务写入不自动重放。修改文档时保留旧版文件，新建版本快照，更新 site.ts 注册表、对应版本与变化摘要，Go 仅提升受影响的键。当前三项覆盖账号服务，说明文件本身不触发额外授权。前后端不匹配时先同步版本再刷新。后续接口可沿用注册和错误封装，本轮未改防滥用、可选授权、模型输出拦截或站内工单。

## 复跑记录

1. 依赖见 README。基线在 backend-go 执行 `go test ./internal/auth/... ./internal/user/... ./internal/platform/config -count=1`，有测试的包通过。frontend 执行 `npm.cmd run test`，21 文件 84 项通过。
2. 用独立 MySQL 8.0.36 回环实例 34930、Redis 7 回环 34931，先创建 phase20_blank、phase20_upgrade、lefit_phase20_test 和下列各专项空库。仅在一次性测试环境运行。阶段 20 没有 Python 或 PG 改动，未执行 AI 服务套件。Playwright 由 NODE_PATH 提供，LEFIT_CHROMIUM 指向匹配的 chromium_headless_shell-1248 可执行文件。

```powershell
# backend-go，新开测试进程，仅对上述临时实例执行
$prefix = 'root@tcp(127.0.0.1:34930)'
$env:LEFIT_REDIS_URL = 'redis://127.0.0.1:34931/1'
foreach ($n in 10,12,13,15,17,20) {
  $env:LEFIT_DATABASE_DSN = "$prefix/lefit_phase$($n)_test?parseTime=true&loc=Asia%2FShanghai"
  Set-Item "env:LEFIT_PHASE$($n)_TEST_DSN" $env:LEFIT_DATABASE_DSN
  go run ./cmd/migrate up
  if ($LASTEXITCODE) { throw '迁移失败' }
}
$env:LEFIT_DATABASE_DSN = "$prefix/phase20_blank?parseTime=true&loc=Asia%2FShanghai"
go run ./cmd/migrate up
# 在 phase20_blank 首次写入一条合成 users 行供旧文件、姿态测试使用，SQL 见阶段 19 复跑记录
go build ./...
go vet ./...
go test ./... -count=1
go test ./... -count=1 -json
$env:LEFIT_TERMS_BROWSER = '1'
go test ./internal/auth -run TestTermsMySQL -count=1 -v -timeout 180s
```

3. **实测通过**。构建、vet、全套测试均退出 0，33 个测试包。JSON 另跑统计顶层 325 通过、7 跳过，分别是 AgentsDesktop、JournalDesktop、MemoryBridge、DailyDesktop、CycleDesktop、MemoryDesktop、PoseDesktop。它们依赖旧专项开关或外部测试服务。阶段 20 单独启用浏览器复跑最终 29.33 秒通过。浏览器脚本由 Go 启动并重写本页截图。
4. frontend 依次 `npm.cmd run typecheck`、`npm.cmd run test`、`npm.cmd run lint`、`npm.cmd run build`。均退出 0，22 文件 87 项通过，主包 2221.50 kB，gzip 713.41 kB，保留大包警告。最初脚本直接 require 触发 Lint，改用 createRequire 及动态导入。首次增加记忆路径时测试代理漏匹配无尾斜杠路径，修复后重新跑通。未修改生产鉴权来适配测试。

## 数据升级与恢复

- **实测通过**。只追加 `000021_terms.up.sql` 与 down。空库 up 得 21、dirty=false。另一库使用仅含 1–20 的迁移副本 up，插入合成旧用户及 USER 关系，切回完整目录连续两次 up 均为 21、dirty=false，旧用户 1，确认 0。写测试确认 1 行后执行 `migrate down 1`，20、dirty=false，旧用户与角色关联 1，确认表消失。重新 up 为 21、dirty=false。未改历史迁移或 PG v1。
- 新表 `user_confirmations` 按 user_id、kind、version 联合去重，confirmed_at 为数据库服务端时间。保存确认不记录密码、请求全文或条款正文。注册时同一 MySQL 事务创建账号、角色关系和三条确认。
- 恢复前先停止写入，备份账号、角色、确认表及对应不可变文档。优先保留新表并配套恢复应用，旧 Go 不具备确认校验，回退后不应对公众提供旧注册路径。确需回退结构时在核准备份后才执行 down 1。**删除确认表会不可逆丢失历史证据**，重新 up 不能重建，需从一致备份恢复或请用户重新确认。未演练生产恢复。测试 MySQL 正常关闭，临时数据与证书已清理，测试 Redis 和 Docker 网络已移除。

## 运营核对

- **受阻，待配置**。真实运营者公开名称、值守邮箱和 ICP 号未提供。不得展示测试编号或联系人。公安三项默认留空，未申报或联网核验。15 个工作日是本版人工答复目标，按实际处理能力审批后使用，未验证值守或邮件送达。首版日期按本轮开发日设定，正式生效前核对。
- 投诉、举报、解释、隐私和未成年人纠正共用公开邮箱。核实未成年人误用后由管理员在「用户管理」禁用账号，阻止后续认证请求并撤销刷新令牌。人工停止相关处理，核查在途任务、附件、索引与第三方副本，处理纠正、删除或申诉。禁用不能撤回已发请求，不承诺自动清理。成年人限制属于产品选择。
- 备案展示核对[工信部办法第十三条](https://www.miit.gov.cn/zcfg/xxtxl/art/2024/art_7c8cc677bfb7433e93e31bbad81142ef.html)。提示、说明与责任边界对照[民法典第 496、497、506 条](https://tjca.miit.gov.cn/zwgk/zcwj/flfg/art/2020/art_20cf1a2e1b854924b5caa744c8045d1f.html)。健康信息、未成年人及权利路径对照[个人信息保护法](https://www.cac.gov.cn/2021-08/20/c_1631050028355286.htm)和[网络数据安全管理条例](https://www.cac.gov.cn/2024-09/30/c_1729384452307680.htm)。注册确认不能代替专项处理依据。
- 经营方式按个人主体、公众可注册和外部模型接入核对。第三方清单按 Compose 默认值说明。对照[DeepSeek 开放平台政策](https://cdn.deepseek.com/policies/zh-CN/deepseek-open-platform-privacy-policy.html)、[阿里云百炼说明](https://help.aliyun.com/zh/model-studio/privacy-notice)及[跨境规定](https://www.cac.gov.cn/2024-03/22/c_1712776611775634.htm)，实际合同、地域、训练开关、日志、备份及各类保存期限仍须运营者确认。未读取真实环境文件。
- 参考[生成式 AI 暂行办法](https://www.cac.gov.cn/2023-07/13/c_1690898327029107.htm)、[深度合成规定](https://www.cac.gov.cn/2022-12/11/c_1672221949354811.htm)、[标识办法](https://www.cac.gov.cn/2025-03/14/c_1743654684782215.htm)及[互联网诊疗监管细则](https://www.nhc.gov.cn/bgt/c100244/202206/2eb5fa9b8869453e98c1183bf65938e8/files/1733795761985_78363.pdf)。[网络安全法](https://www.cac.gov.cn/2025-12/29/c_1768735112911946.htm)与[事件报告办法](https://www.cac.gov.cn/2025-09/15/c_1759583017717009.htm)涉及的安全日志与应急执行另需核实。本轮文案不构成正式上线或法律合规结论。

## 文件核对

根目录无 Git。按改前改后 SHA-256 核对本轮源码、配置示例及说明，排除真实环境文件、缓存、构建产物和测试数据。截图单列在上表，本记录自身不计入摘要。新增本地通用图标独立列入。

| 文件 | 改前 SHA-256 前 12 位 | 改后 SHA-256 前 12 位 |
|---|---|---|
| `.env.example` | cebe6a314468 | 2cf7fdceba26 |
| `README.md` | 77d66023d830 | 105dc1ff806d |
| `backend-go/cmd/api/main.go` | 1b202518dc80 | ff68a47cd1da |
| `backend-go/internal/auth/dto/dto.go` | 049a82d18c8e | b3687ccaff6f |
| `backend-go/internal/auth/handler/handler_test.go` | 223cd365cce2 | 753d1d33b11d |
| `backend-go/internal/auth/public.go` | 新增 | 865ac11715a3 |
| `backend-go/internal/auth/public_test.go` | 新增 | 51e1e82a2cb3 |
| `backend-go/internal/auth/service/service.go` | e878f72d0db1 | 08bd5d745b4e |
| `backend-go/internal/auth/service/service_test.go` | a243d717fefe | 43b5a22d63b8 |
| `backend-go/internal/common/apperr/apperr.go` | b12f6e9e6e0f | 5966da4f75cf |
| `backend-go/internal/memory/router.go` | dc1f570ab2c4 | c6911bed05e7 |
| `backend-go/internal/platform/config/config.go` | ccc5e2c7e87b | 2436eab757e8 |
| `backend-go/internal/platform/config/config_test.go` | 8db1e024b974 | f45b37115650 |
| `backend-go/internal/terms/terms.go` | 新增 | b98d243cf8ee |
| `backend-go/internal/testsupport/authfake/repos.go` | 2532439ee655 | 005e3bc7efef |
| `backend-go/internal/user/repository/user_repo.go` | 52cc85adeaa8 | 9edf6ff25862 |
| `backend-go/migrations/000021_terms.down.sql` | 新增 | a3981e1457d3 |
| `backend-go/migrations/000021_terms.up.sql` | 新增 | 9a368bb1f9e9 |
| `deploy/.env.example` | 4e2ca4f1d5e7 | bbe445f51bf9 |
| `deploy/compose.yaml` | 81bcc29c7c9d | 6667c65ab9ea |
| `docs/error-codes.md` | f4f4e51c94b0 | bd59b85da4a2 |
| `frontend/public/record.svg` | 新增 | 630fe0283659 |
| `frontend/scripts/terms-desktop.cjs` | 新增 | 1174730b459c |
| `frontend/src/App.vue` | 0b84dc29626f | 3dd09fd8a7d8 |
| `frontend/src/api/http.ts` | 9129510e8243 | 2f3d4e83de88 |
| `frontend/src/assets/main.css` | c7891e3f3e25 | af4e41c6007b |
| `frontend/src/components/chat/ChatComposer.vue` | 800fea6d90a2 | 586d96575b20 |
| `frontend/src/components/chat/ResourceAsk.vue` | 8519e461c15b | 644cae8fe190 |
| `frontend/src/components/chat/TrainingPlanCard.vue` | 7f9901024d97 | 7087640efd47 |
| `frontend/src/components/checkin/PhotoPicker.vue` | 824ace07fb2b | 9500c6240c07 |
| `frontend/src/components/legal/ConfirmationFields.vue` | 新增 | 4e8622be4692 |
| `frontend/src/components/legal/LegalArticle.vue` | 新增 | 3dd5ca111348 |
| `frontend/src/components/legal/ReviewTerms.vue` | 新增 | 234338ceb0b0 |
| `frontend/src/components/legal/RiskNotice.vue` | 新增 | 910b2546c10c |
| `frontend/src/components/legal/SiteFooter.vue` | 新增 | 8770d606e95f |
| `frontend/src/composables/useChatStream.ts` | 5c5f14410950 | 80aa05d128a3 |
| `frontend/src/layouts/UserLayout.vue` | c8aba8b67fcb | 9a07aa323759 |
| `frontend/src/legal/2026-12-18.ts` | 新增 | c425bf24cea3 |
| `frontend/src/legal/site.test.ts` | 新增 | 0fefc35db9f2 |
| `frontend/src/legal/site.ts` | 新增 | 45e9af5d7499 |
| `frontend/src/main.ts` | 80f396f9492e | e731b60861a1 |
| `frontend/src/router/index.ts` | b5001378be5a | 828424213e46 |
| `frontend/src/stores/auth.ts` | 102f8ff781f1 | cc6a4722fecc |
| `frontend/src/types/api.ts` | 5d0625f28939 | ddfe3504250e |
| `frontend/src/views/LegalView.vue` | 新增 | ef0669d3c3d3 |
| `frontend/src/views/admin/AdminUsersView.vue` | 9e3c4167ecf9 | 7daa8f2d9b6f |
| `frontend/src/views/auth/RegisterView.vue` | 61277760ca16 | 6ac91e7438aa |
| `frontend/src/views/user/ChatView.vue` | 596ab1f59d01 | 986ee3ea808f |
| `frontend/src/views/user/CheckinConfirmView.vue` | 32dd489a6bef | dba635a26e6b |
| `frontend/src/views/user/CheckinView.vue` | 77a56b36017e | 2a75f765f117 |
| `frontend/src/views/user/CycleView.vue` | 0bd36eca8e1f | e8b0176bf9a0 |
| `frontend/src/views/user/MemoryView.vue` | cfe67653b383 | 604badea2130 |
| `frontend/src/views/user/PoseHomeView.vue` | b5224fe21f52 | 0688a7e106ff |
| `frontend/src/views/user/PoseSessionView.vue` | 9462ea39c33a | 69806feaf882 |
| `frontend/src/views/user/WorkoutView.vue` | 97e245cd4b52 | aae25ad96c1c |
