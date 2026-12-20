# 阶段 02 验收汇总（02.6）

- 验收日期：2026-12-02
- 范围：`00-通用约束.md`、`01-工程骨架与鉴权.md`、`02-健身档案与器械.md`
- 环境：Windows 11 / Go 1.27.3 / Node 24.15.0 / npm 11.12.1 / MySQL 8.0.36（Docker `lefit-mysql-dev`，`127.0.0.1:3307`）
- 迁移版本：5（dirty: false）
- 自动化统计：后端全量测试通过（阶段 01 的 48 个 + 本阶段新增 31 个）；前端 12 个测试通过
- 结论：02.6 四条全部通过；未验证项与已知缺口单独列出

## 02.6 逐条验收

| 条款 | 结论 | 证据（命令、测试名、输出摘要） |
|---|---|---|
| 用户无法通过替换 ID 读取或修改他人档案、指标、条件或文件 | 通过 | 真实 API：A/B 各自 `PUT /profile` 后 `GET /profile` 分别返回 A=80.5、B=70.5；A/B 指标分别 total=2、首条 80.1 / 70.1；B 用 A 的 condition id 调 `PUT /profile/conditions/:id` → `2002 PROFILE_CONDITION_NOT_FOUND`，B 条件数 0；USER A 读 ADMIN 私有文件 → HTTP 404，ADMIN 读同一文件 → HTTP 200。测试：`TestUpdateConditionMapsMissingRowToConditionNotFound`、`TestOpenEnforcesOwnershipAndPublishedReference`。归属过滤均写在 SQL `WHERE user_id = ?` 或 `WHERE id = ? AND user_id = ?` 中 |
| “未知伤病”不当作“无伤病”；active 与 recovered 可区分 | 通过 | 真实 API：新用户初始 `injury_status=unconfirmed`；新增 active 条件后 `has_conditions`；存在 active 条件时 `PUT /profile/injury-status {"status":"none"}` → `2011 INJURY_STATUS_INVALID`；条件改为 recovered 后同一请求成功并返回 `none`；再建 active 条件后回到 `has_conditions`；条件列表同时返回 `active,recovered`。测试：`TestUpdateInjuryStatusRejectsNoneWithActiveConditions`、`TestCreateConditionMarksHasConditions` |
| 器械下架后 USER 列表和详情都不可访问 | 通过 | 真实 API（按验收分类过滤）：草稿时 USER 列表 total=0、详情 `2003 EQUIPMENT_NOT_FOUND`、图片 HTTP 404；发布后 total=1、详情名称/步骤/目标肌群/常见错误/注意事项齐全、图片 HTTP 200；再次下架后 total=0、详情 `2003`、图片 HTTP 404。测试：`TestGetPublishedMapsMissingToEquipmentNotFound`、`TestUpdateStatusReturnsNewStatus` |
| 器械详情字段、首次档案引导和聚合页空状态均有前端与接口验证 | 通过 | API：发布器械详情返回使用步骤 2 条、目标肌群/常见错误/注意事项各 1 条。前端 Vitest：`BodyMetricChart` 空数据、单点、多点 3 个用例通过。浏览器实测：新用户 `/profile` 显示首次引导和训练计划/饮食打卡/姿态课程三个空状态卡片；默认值提交首次档案成功，跳回聚合页并显示 70kg、初始指标和趋势图；已有多指标用户显示 3 个图点、3 行指标表和中文伤病记录；器械列表/详情显示真实图片与全部字段；管理端用户列表禁用/启用行状态即时变化；器械编辑页四组内容与图片正确回填 |

## 02.5 交付范围核对

| 交付项 | 状态 | 说明 |
|---|---|---|
| 档案/指标/伤病 SQL 迁移与 API | 完成 | 000002 迁移；`GET/PUT /profile`、`PUT /profile/injury-status`、指标列表/追加、伤病列表/新增/更新 |
| 档案首次引导、编辑、指标趋势、伤病管理 | 完成 | 前端 `ProfileEditView`、`ProfileView`、`BodyMetricChart`、`ConditionSection`；浏览器实测 |
| 器械分类、资料、图片、指导内容 USER/ADMIN API | 完成 | 000003/000004 迁移；分类 CRUD、器械 CRUD、发布/下架、图片上传与授权读取 |
| 器械首页和详情 | 完成 | 前端列表、详情、图片 blob 展示；空状态与下架不可见均已实测 |
| 管理端用户列表、启用/禁用界面与服务端接口 | 完成 | `GET /admin/users`、`PUT /admin/users/:id/status`；前端列表、筛选、确认弹窗、行状态更新 |
| 管理端器械维护界面 | 完成（部分流程人工验证） | 列表、发布/下架、分类管理、编辑回填与图片预览已验证；新建器械的浏览器端完整点击流程未单独执行，创建/上传由真实 API 验证 |
| 个人训练档案聚合页与真实身体趋势 | 完成 | 身体趋势、指标录入、伤病管理为真实数据；计划/打卡/姿态为独立空状态卡片，无示例数据 |

## 执行命令与结果

```text
$ go build ./...
$ go vet ./...
$ go test ./... -count=1
ok  lefit/backend/internal/auth/handler
ok  lefit/backend/internal/auth/service
ok  lefit/backend/internal/auth/token
ok  lefit/backend/internal/middleware
ok  lefit/backend/internal/platform/health
ok  lefit/backend/internal/profile/service
ok  lefit/backend/internal/equipment/service
ok  lefit/backend/internal/file/service
ok  lefit/backend/internal/user/service
FAIL 行数：0

$ go run ./cmd/migrate up
version: 5 dirty: false

$ npm run typecheck          → 退出码 0
$ npm run test               → Test Files 3 passed，Tests 12 passed
$ npm run lint               → 0 errors, 0 warnings
$ npm run build              → 1535 modules transformed，built in 4.73s
                               仅 1,034 kB chunk 体积警告
```

## 关键真实请求摘要

```text
profile isolation: A=80.5 B=70.5
metric isolation: A total=2 first=80.1 B total=2 first=70.1
condition isolation: A id=3 B-update=2002/PROFILE_CONDITION_NOT_FOUND B-count=0
injury states: initial=unconfirmed after-active=0 status-now=has_conditions
  none-with-active=2011/INJURY_STATUS_INVALID
  none-after-recovered=0 status=none after-new-active=0 statuses=active,recovered
private file: user=404 admin=200
draft: list_total=0 detail=2003/EQUIPMENT_NOT_FOUND file=404
published: list_total=1 steps=2 muscles=1 mistakes=1 precautions=1 file=200
unpublished: list_total=0 detail=2003/EQUIPMENT_NOT_FOUND file=404
admin toggle: disable=0/disabled old-token=1007/AUTH_ACCOUNT_DISABLED
  refresh=1006/AUTH_REFRESH_REUSED filtered=1 audit=user.disable success
  enable=0/active relogin=0
```

## 未验证项（单独列出，不并入通过结论）

| 项目 | 原因 | 后续 |
|---|---|---|
| HTTPS、生产域名 Secure Cookie | 属阶段 09 | 09 部署时验证 |
| CSRF token、限流、安全响应头 | 属阶段 08/09；当前仅 HttpOnly + SameSite=Lax | 08/09 补齐 |
| Dockerfile、compose、Nginx 编排 | 属阶段 09 | 09 实现 |
| 自动化数据库集成测试 / 浏览器 E2E | 真实 API 与浏览器均为人工执行，未固化为测试 | 后续加环境门控集成/E2E |
| 管理端新建器械的完整浏览器点击流程 | 仅验证编辑回填；创建、上传、发布由真实 API 验证 | 后续补浏览器流程或 E2E |
| JPEG 实际文件上传 | 真实冒烟使用 PNG；JPEG 走同一解码分支但未单独建样例 | 补 JPEG 用例 |
| 并发、压力与竞态专项 | 未执行 | 后续按需 |
| 失败操作审计行 | 当前审计只记录成功事务 | 08 定义失败审计策略 |

## 已知缺口

- `user_profiles.available_equipment` 目前保存分类 ID 数组，未校验 ID 是否真实存在；阶段 05 若需精确匹配，应补校验或改为关联表。
- 禁用账号后刷新令牌被撤销，刷新返回 `1006 AUTH_REFRESH_REUSED` 而非 `1007 AUTH_ACCOUNT_DISABLED`；拒绝结果正确，但错误语义是复用检测。
- 审计只记录成功操作；失败仅进结构化日志。
- 器械只支持单张封面图；无多图、无孤立文件清理任务。
- 文件上传只接受 JPEG/PNG，WebP 会被拒绝。
- 管理端用户列表只展示 USER 角色，管理员账号不在列表中。
- 前端生产包约 1,034 kB（Element Plus 全量引入），仅有构建警告。
- 本地开发库保留了验收测试账号、档案、器械与分类数据。

## 交接

```text
已完成阶段：02 健身档案、器械与管理端基础

已验证（含命令和结果）：
- go build ./... / go vet ./... → 退出码 0
- go test ./... -count=1 → 9 个包 ok，失败 0
- 新增 31 个后端测试：profile 12、file 5、equipment 9、user 5，全部 PASS
- npm run typecheck / lint → 退出码 0，0 warning
- npm run test → 3 个文件、12 个用例通过
- npm run build → 1535 modules，4.73s
- migrate up → version 5 dirty: false；000002–000005 均已在本阶段做过 up/down/up 验证
- 真实 API：档案/指标/条件跨用户隔离、unconfirmed/none/has_conditions 三态、active/recovered、
  器械草稿/发布/下架、图片 404/200、ADMIN 启停 1007、刷新 1006、审计 user.disable success
- 浏览器：空状态、首次引导提交、趋势图、伤病中文、器械列表/详情/图片、管理端用户启停、
  器械列表/分类/编辑回填

未验证：
- HTTPS、Secure Cookie、CSRF、限流、安全响应头
- Dockerfile / compose / Nginx 编排
- 自动化数据库集成测试与浏览器 E2E
- 管理端新建器械的完整浏览器点击流程
- JPEG 实际文件、并发/压力、失败审计

已知缺口：
- available_equipment 未校验分类 ID
- 禁用后刷新返回 1006 而非 1007
- 审计只记录成功操作
- 单张器械封面图，无孤立文件清理
- 前端 bundle 约 1,034 kB
- 开发库保留验收测试数据

目录结构变化：
- backend-go/internal/profile/{model,dto,repository,service,handler} + router.go
- backend-go/internal/equipment/{model,dto,repository,service,handler} + router.go
- backend-go/internal/file/{model,dto,repository,service,handler} + router.go
- backend-go/internal/audit/model
- backend-go/internal/user/{dto,service}、admin_repo.go、admin_handler.go、router.go
- backend-go/migrations/000002_profile、000003_file、000004_equipment、000005_admin_audit
- backend-go/internal/platform/config（storage 配置）、configs/config.yaml、.env.example
- frontend/src/types/{profile,equipment,admin}.ts、api/{profile,equipment,admin,files}.ts
- frontend/src/components/{FileImage,profile/*,equipment/*}
- frontend/src/views/user/{Profile,ProfileEdit,EquipmentList,EquipmentDetail}.vue
- frontend/src/views/admin/{AdminUsers,AdminEquipment,AdminEquipmentEdit,AdminEquipmentCategories}.vue
- frontend/src/router、layouts、HomeView
- docs/error-codes.md、docs/phase-02-acceptance.md
```