# 阶段 01 验收汇总（01.6）

- 验收日期：2026-12-02
- 范围：`00-通用约束.md`、`01-工程骨架与鉴权.md`
- 环境：Windows 11 / Go 1.27.3 / Node 24.15.0 / npm 11.12.1 / MySQL 8.0.36（Docker 临时容器，`127.0.0.1:3307`）
- 自动化统计：后端 48 个测试、前端 9 个测试全部通过
- 结论：01.6 的 12 个检查点全部通过，无失败项；未执行项与已知缺口单独列出

## 01.6 逐条验收

| 条款 | 通过/失败/未执行 | 证据（命令、测试名、输出摘要） |
|---|---|---|
| 1. 新用户只能注册为 USER | 通过 | `TestRegisterAssignsUserRoleAndHashesPassword`；真实 `POST /auth/register` 返回 `"role":"USER"`，库中 `user_roles` 仅 USER |
| 2. 伪造角色无效 | 通过 | `TestRegisterIgnoresClientSuppliedRole`：请求体带 `"role":"ADMIN"`，响应与数据库仍为 USER |
| 3. USER 无法访问 ADMIN 示例端点 | 通过 | `TestUserCannotAccessAdminEndpoint`；真实请求 USER → `1008 AUTH_FORBIDDEN`，ADMIN → `200 {"pong":true}` |
| 4. 访问令牌不持久化到浏览器本地存储 | 通过 | Vitest `keeps the access token in memory and never in web storage`；浏览器实测 `localStorage=0`、`sessionStorage=0`、`document.cookie=""` |
| 5. 刷新令牌轮换 | 通过 | `TestRefreshRotatesToken`；真实 refresh 成功，库中旧令牌 `revoked_at` 非空且 `replaced_by` 指向新令牌 |
| 6. 刷新令牌复用被拒并撤销全族 | 通过 | `TestRefreshReuseRevokesWholeFamily`；真实复用旧令牌 → `1006 AUTH_REFRESH_REUSED`，该用户活跃令牌数变为 0 |
| 7. 退出后刷新失效 | 通过 | `TestLogoutIsIdempotent`、`TestLogoutWithoutCookieIsIdempotent`；真实 logout 后 Cookie 清除 |
| 8. 禁用账号后访问拒绝 | 通过 | `TestAuthRejectsDisabledUserOnEveryRequest`（既有 access token → `1007`）、`TestRefreshRejectsDisabledUser`；真实库改 `status=0` 后 `/users/me` 返回 `1007` |
| 9. SQL 迁移可独立初始化数据库 | 通过 | `go run ./cmd/migrate up` → `version: 1 dirty: false`；`down all` → `version: none`；再次 `up` → `version: 1 dirty: false` |
| 10. 健康检查不泄露密钥或内部配置 | 通过 | `TestHealthzDoesNotTouchDatabase`、`TestReadyzFailsWithoutLeakingCause`；正文仅 `status`/`db`；异常原因只进日志 |
| 11. `go build ./...` 真实执行 | 通过 | `BUILD_EXIT=0`；`go vet ./...` 同样通过 |
| 12. 前端类型检查与本阶段测试真实执行 | 通过 | `npm run typecheck` 退出码 0；后端 `go test ./...` 5 个包全 ok（48 用例）；前端 `vitest` 9/9；`npm run lint`、`npm run build` 通过 |

## 关键证据摘要

```text
$ go run ./cmd/migrate up        → version: 1 dirty: false
$ go run ./cmd/migrate down all  → version: none
$ go run ./cmd/migrate up        → version: 1 dirty: false
$ go run ./cmd/adminseed         → admin "admin" created
$ go run ./cmd/adminseed         → admin "admin" already exists; ADMIN role ensured

GET  /healthz  → {"code":0,...,"data":{"status":"ok"}}
GET  /readyz   → {"code":0,...,"data":{"db":"ok","status":"ok"}}
GET  /api/v1/users/me（USER）            → 200，role=USER
GET  /api/v1/admin/ping（USER）          → {"code":1008,"error_key":"AUTH_FORBIDDEN"}
GET  /api/v1/admin/ping（ADMIN）         → {"code":0,"data":{"pong":true}}
禁用 alice 后用既有 access token 请求 → {"code":1007,"error_key":"AUTH_ACCOUNT_DISABLED"}
复用旧 refresh token                     → {"code":1006,"error_key":"AUTH_REFRESH_REUSED"}，活跃令牌数 0
```

```text
后端：go build ./... → 0；go vet ./... → 0；go test ./... -count=1
ok  internal/auth/handler 0.378s
ok  internal/auth/service 0.256s
ok  internal/auth/token 0.264s
ok  internal/middleware 0.371s
ok  internal/platform/health 0.334s

前端：npm ci → added 346 packages
npm run typecheck → 0
npm run test → Test Files 2 passed，Tests 9 passed
npm run lint → 0
npm run build → 1490 modules transformed，built in 5.08s
```

浏览器实测（真实后端）：USER/ADMIN 登录、刷新页面后会话恢复、USER 访问 `/admin` 得 403、退出回登录页、管理页显示“管理员接口连通：GET /api/v1/admin/ping”。

## 01.5 交付范围核对

| 交付项 | 状态 | 说明 |
|---|---|---|
| 配置加载、MySQL 连接池、JSON 日志、request_id、恢复/CORS/鉴权中间件、healthz/readyz | 完成 | 均有实现与测试 |
| 用户/角色/账号状态/刷新令牌迁移（含 up/down） | 完成 | 真实 MySQL 双向验证 |
| 注册、登录、刷新、退出、禁用处理、管理员初始化 | 完成 | 真实 MySQL 验证，seed 幂等 |
| 登录/注册页、两套布局、角色跳转、路由守卫、可读错误提示 | 完成 | 浏览器实测 |
| `.env.example`、本地启动说明、必填配置说明 | 完成 | `README.md`、`.env.example` |

## 未执行项（单独列出，不并入通过结论）

| 项目 | 原因 | 后续 |
|---|---|---|
| HTTPS、生产域名 Cookie `Secure=true` | 属阶段 09 | 09 部署时验证 |
| Dockerfile、compose、Nginx 实际编排 | 属阶段 09；`deploy/docker`、`deploy/nginx` 目录已建 | 09 填充 |
| CSRF token 防护 | 当前仅 HttpOnly + SameSite=Lax + JSON 接口，无独立 token | 在 01/08 补齐双提交或 Origin 校验 |
| 自动化数据库集成测试 | 已手工执行真实 API 验证，未固化为测试 | 后续加 env 门控集成测试 |
| `ai-service` 最小入口 | 01.3.1 中为可选目录边界 | 阶段 03 实现 |

## 已知缺口

- CSRF：见上表；SameSite=Lax 可阻止跨站 POST 携带刷新 Cookie，但不等同于完整 CSRF 防护。
- GORM 默认 logger 在 `adminseed` 首次查询时输出非 JSON 的 `record not found` 噪声；不影响结果，建议后续接入 slog 适配并忽略预期未找到。
- 前端生产包约 990 kB（Element Plus 全量引入），仅有构建警告，不影响功能；后续可按需引入或分包。
- 临时 MySQL 容器无持久卷，容器删除即丢测试数据；09 编排应使用 volume。
- 临时容器在验证期间曾被外部信号停止一次，已重建容器、重跑迁移与种子后完成验收。

## 交接

```text
已完成阶段：01 工程骨架与鉴权

已验证（含命令和结果）：
- go build ./... / go vet ./... → 退出码 0
- go test ./... -count=1 → 5 个包 ok，48 个测试通过
- npm ci → 346 包；npm run typecheck / lint → 退出码 0
- npm run test → 9/9 通过；npm run build → 成功（1490 modules）
- migrate up / down all / up → 1 / none / 1
- adminseed 连续两次 → 创建 / 幂等确认
- 真实 API：healthz、readyz、注册、登录、刷新轮换、复用检测 1006、禁用 1007、USER 403、ADMIN 200
- 浏览器：USER/ADMIN 登录、会话恢复、403、退出、管理页 admin ping

未验证：
- HTTPS 与生产 Secure Cookie
- Dockerfile / compose / Nginx 编排
- 自动化数据库集成测试

已知缺口：
- 独立 CSRF token 未实现（仅 SameSite=Lax + HttpOnly）
- GORM 预期未找到日志为非 JSON 噪声
- 前端 bundle 约 990 kB
- 临时 MySQL 无持久卷
- ai-service 最小入口留待阶段 03

目录结构变化：
- backend-go/cmd/{api,migrate,adminseed}
- backend-go/internal/{auth,user,middleware,platform,common,testsupport}
- backend-go/{migrations,configs}
- frontend/src/{api,layouts,router,stores,types,views,assets,components}
- deploy/{docker,nginx}（空目录，阶段 09 填充）
- docs/{compatibility-matrix.md,error-codes.md,phase-01-acceptance.md}
- 根：README.md、.env.example、.gitignore、.claude/launch.json
```