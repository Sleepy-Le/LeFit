# LeFit 阶段 12 验收记录 · 器械、肌群与标准动作库

2026-12-15，Windows 中文桌面。依据[阶段索引](ai-prompts/README.md)、[12-equipment.md](ai-prompts/12-equipment.md)、[阶段 11 验收](phase-11-acceptance.md)和当前源码执行。指定的 `docs/ai-prompts/12-journal.md` 在当前目录不存在，手帐对应阶段 11。沿用阶段 02 器械、文件、角色与审计，复用已有计划、内部工具、姿态码及图片组件。未执行阶段 13，未改手帐逻辑、日常数据库或生产环境。

**结论**　隔离 MySQL、Go 路由、Python 内部客户端、Vue 和 Chromium 主流程通过。13 件器械按 12 + 1 分页，详情返回仍在第 2 页。下架后新请求不再返回对应内容，旧计划名称仍可读。缓存服务使用协议替身，真实 Redis、OSS 和外部模型待复验。教学资料全部以草稿交付。

## 桌面点击路径

1. 用测试管理员登录，在「器械管理 → 标准动作」新建或编辑。填名称、别名、动作模式、主次肌群、是否徒手、步骤和资料来源。主次肌群不能重叠。三个内置姿态动作的名称和映射受保护。未核实内容点「保存草稿」，核实后才点「核实后发布」。已发布动作可点「编辑 → 下架并存为草稿」。
2. 「器械管理 → 分类管理」建分类，再点「新建器械」或「编辑」。填简介、器械别名、标准肌群、关联动作和准备调节要点。旧目标肌群文本单独保留。可上传封面，使用步骤每行一条，按序号上传步骤图。调整文字顺序后核对图序。填常见错误、注意事项和来源，保存草稿后检查回填。
3. 发布器械和要公开的关联动作。草稿器械不会作为可用选项出现，非徒手动作至少需要一件已发布的关联器械。已发布资料点「保存草稿」会同时下架并保留图片。「保存并发布」先保存草稿，再发发布请求，第二步失败时可打开原记录重试。列表单独「下架」沿用旧封面清理行为，独立封面需重传，共用图不删除，步骤图留在草稿。
4. 换普通用户进入「器械库 → 器械资料」。选分类，点肌群按钮，输入器械名、动作名或别名后回车。用 Tab、回车及分页控件进入详情，依次看认识器械、准备与调节、动作步骤、常见错误、注意事项、来源和关联动作。刷新、浏览器返回或点「返回器械库」保留查询，点「重置」清空。
5. 在详情的「关联动作」或「器械库 → 标准动作」点「查找替代动作」。选训练部位、可用器械、避开肌群、排除动作，点「查询候选」。器械留空只看徒手。无候选会显示原因。该操作只读，不修改计划，不进行医疗判断。
6. 管理端下架后重新搜索并访问原详情。用户应看不到对应资料。既有计划卡片仍显示原名称，包括无法识别的自定义动作。没有增加训练记录入口。

## 安装、导入与恢复

在 `backend-go` 目录设置 `LEFIT_DATABASE_DSN` 指向获准的独立 MySQL 8 测试库，连接启用 `parseTime=true&loc=Asia%2FShanghai`。检查库名和端口，禁止在常用库试回退。以下命令使用当前进程环境，不需在文档中填写凭证。

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate version
go run ./cmd/catalog
go run ./cmd/catalog -apply -seed
go run ./cmd/catalog -apply -seed
```

- 仅新增 `000015_catalog.up.sql` 与对应 down。`equipment.guide` 为可空 JSON，原 `target_muscles` 及旧步骤不改。`exercises` 存标准动作，`equipment_exercises` 以器械、动作双外键和联合主键关联。`catalog_revision` 保存缓存版本。无 PostgreSQL、Redis 数据结构迁移。
- `catalog` 默认只读，标准输出即未匹配报告，可用 `go run ./cmd/catalog | Set-Content -Encoding utf8 catalog-report.txt` 留存。`-apply` 仅追加唯一匹配的肌群码，不覆盖手工映射。`-seed` 单独可用，首次导入四个动作和一个训练垫草稿，建立三条关系。再次导入不会覆盖管理员编辑或重建已主动删除的训练垫。已存在内置种子时跳过训练垫创建。导入命令不自动发布。
- 隔离 MySQL 8.0.36 的 `lefit_phase12_test`、`lefit_phase10_test` 及 `catalog_seed` 空库 up 到 15，dirty=false。`catalog_upgrade` 从空库 up 后用 `go run ./cmd/migrate down 1` 到 14，插入带旧肌群的已发布器械，执行 up、预览、两次 -apply、down 1、up，版本 15 → 14 → 15，dirty=false。两次写入分别改变 1、0 条。退回 14 后名称、状态和三个原词均一致。
- 实测报告中 `equipment_id=1` 的“胸大肌”唯一匹配 `chest`。“腿部”候选 `[quads hamstrings calves]`，“未识别”候选 `[]`，均不写入。`catalog_seed` 重跑两次导入确认 1 件器械、4 个动作、3 条关联，均未发布。早期迁移往返使用未导入教学数据的库。
- 回退前停写、暂停文件清理、备份全库及引用对象并在副本验证。down 1 会删除目录表、关系和 guide，旧器械表内已导入的普通行仍会保留。只有允许舍弃新增字段和目录且无须保留新引用时才在隔离副本执行 down 1 并配套旧应用。已有实际内容时保留 15 全量备份，用升级前快照在另库恢复旧应用，核对图片、计划快照、行数和版本再切换。旧版看不到步骤图引用，不可对共享对象运行清理。未对真实业务数据回退。

## 未审核清单

所有文字为参考公开条目整理的中文教学草稿，无审核人或审核结论。肌群分组、别名及动作模式是项目编辑分类。姿态码沿用[阶段 07 限制](pose-limitations.md)与 `000012_pose.up.sql`，不代表本轮完成动作检测实测。

| 草稿 | 资料来源 | 姿态码或关联 |
|---|---|---|
| 深蹲 | [ACE Bodyweight Squat](https://www.acefitness.org/resources/everyone/exercise-library/135/bodyweight-squat/) | squat |
| 俯卧撑 | [ACE Push-up](https://www.acefitness.org/resources/everyone/exercise-library/41/push-up/) | pushup |
| 平板支撑 | [ACE Front Plank](https://www.acefitness.org/resources/everyone/exercise-library/32/front-plank/) | plank |
| 跪姿俯卧撑 | [ACE Bent Knee Push-up](https://www.acefitness.org/resources/everyone/exercise-library/13/bent-knee-push-up/) | 无检测 |
| 训练垫 | [ACE 跪姿俯卧撑的垫上准备与动作](https://www.acefitness.org/resources/everyone/exercise-library/13/bent-knee-push-up/) | 俯卧撑、平板支撑、跪姿俯卧撑。无配图 |

## API

公开接口沿用 `/api/v1`、登录上下文、统一 code、error_key、message、data、request_id。管理写入走 ADMIN 和 AdminAudit，动作操作为 exercise.create、exercise.update。内部接口在独立监听器使用 X-Internal-Key、来源限制和 X-Request-ID。浏览器不直连内部接口。

| 路径 | 约定 |
|---|---|
| GET /equipment-categories | 仅计入已发布器械 |
| GET /equipment?query=伏地挺身&muscle=chest&category_id=2&page=1&size=12 | 条件按交集筛选。关键词至多 100 字，覆盖器械名、摘要、别名、旧肌群、肌群同义词和已发布动作名或别名。肌群码匹配器械及已发布动作主次肌群。默认 10，最大 100，返回 items、page、size、total |
| GET /equipment/:id | data.equipment 包含原字段、guide、已发布 exercises。下架或不存在返回 404 EQUIPMENT_NOT_FOUND |
| GET /exercises，GET /admin/exercises | data.muscles 提供 code、name、aliases。data.items 为动作，equipment 为器械选项。管理端可取草稿，用户只取已发布且有可用方式的动作 |
| POST /admin/exercises，PUT /admin/exercises/:id | 全量动作字段见下，返回 data.exercise。姿态码由导入维护，自建动作默认无检测 |
| POST /admin/equipment，PUT /admin/equipment/:id | 新建为草稿。更新省略 guide 或 exercise_ids 保留对应扩展，空数组清除关联。save_as_draft=true 时同事务转草稿。原 PUT /admin/equipment/:id/status 继续接受 draft、published |
| POST /exercises/:id/alternatives | 只读。返回 items，每项含 exercise 和 reason。无候选或原动作不可用返回空数组和顶层 reason |
| GET /internal/v1/equipment/published 及其 /:id | 搜索参数同公开列表，使用 limit 替代 size，默认 3、最多 5。items 含详情，附分页总数。单项直接返回详情 |
| GET /internal/v1/exercises/published | query、muscle、page、limit。器械检索为空时由动作指导工具查询，支持问题中出现的动作名和别名。独立动作 ID 不用作器械 ID |

动作写入示例仅演示字段。名称、模式、来源、步骤不能为空，主要肌群至少一个。模式由管理员维护，候选要求模式相同、至少一个共同主肌群且符合选定部位。排除肌群同时检查主次肌群。候选不会自动判断伤病或训练强度是否适合。

```json
{"name":"跪姿俯卧撑","aliases":["屈膝俯卧撑"],"primary_muscles":["chest"],"secondary_muscles":["triceps","shoulders","core"],"bodyweight":true,"pattern":"水平推","steps":"双膝着地，保持膝到肩平直，屈肘后推回。","source":"https://www.acefitness.org/resources/everyone/exercise-library/13/bent-knee-push-up/","status":"draft"}
```

器械写入示例。替换为实际分类、动作和本人已确认的器械图 ID。步骤图按下标对应，未配图用 null。新封面和步骤图须为本人已就绪的 equipment_image。旧版 legacy 封面仅在原引用不变且本人所有、状态有效时兼容。

```json
{
  "category_id":2,"name":"训练垫","summary":"地面练习用垫","image_file_id":null,
  "target_muscles":["胸肌"],"usage_steps":["双膝着地","屈肘下降后推回"],
  "common_mistakes":["塌腰"],"precautions":["不适时停止"],
  "guide":{"aliases":["运动垫"],"muscles":["chest","triceps"],"preparation":["铺平垫子"],"step_images":[null,28],"source":"ACE Bent Knee Push-up"},
  "exercise_ids":[2,4],"save_as_draft":true
}
```

替代查询示例为 `{"muscle":"chest","equipment_ids":[7],"avoid_muscles":["biceps"],"exclude_exercise_ids":[13]}`。可用器械是设备 ID，不直接使用档案中的分类 ID。拒绝未知限制字段和非法肌群，错误为 400 AUTH_INVALID_INPUT。普通用户维护资料或缺内部密钥返回 403 AUTH_FORBIDDEN，错误归属或用途的文件返回 404 FILE_NOT_FOUND。

计划仍为 1.0。单项可为 `{"name":"伏地挺身","exercise_id":2,"equipment_id":7,"sets":3,"reps":"8","rpe":6,"rest_seconds":60}`。exercise_id 可省略或为 null，非空时为 1 至 9007199254740991 的整数。模型生成的编号由 Python 移除，规则替换时清除旧编号。Go 按已发布动作唯一精确名称、唯一精确别名的顺序确定 ID。只去首尾空白并忽略大小写。歧义和未知项保留原文。已有明确 ID 下架后不自动改配其他动作，读响应去掉失效动作 ID。历史快照和原 equipment_id 不改，卡片保持纯文本。

## 实测记录

修改前分别运行 `go test ./internal/equipment/... ./internal/plan/... ./internal/file/... -count=1`、`uv run python -m pytest -q -k 'plan or equipment or exercise_guide'`、`npm.cmd run test`。Go 相关包通过，Python 19 通过，前端 14 文件 59 通过。

| 目录 | 最终命令 | 本次结果 |
|---|---|---|
| backend-go | `go build ./...` | 退出 0 |
| backend-go | `go vet ./...` | 退出 0 |
| backend-go | `go test ./... -count=1` | 退出 0，29 个测试包 ok。设置 LEFIT_DATABASE_DSN、LEFIT_PHASE12_TEST_DSN 指向 lefit_phase12_test，LEFIT_PHASE10_TEST_DSN 指向 lefit_phase10_test，常规全量未配置 Redis |
| backend-go | `go test ./internal/equipment -v -count=1`、`go test ./internal/plan/service -count=1` | MySQL、词表、快照及 ID 校验通过。复跑前分别迁移 lefit_phase12_test、lefit_phase10_test，测试会写合成记录 |
| ai-service | `uv run ruff check .`、`uv run python -m pytest` | 静态检查通过，129 通过、7 跳过。知识评估 1、意图评估 1、Redis 缓存 1、PostgreSQL 存储 4 |
| frontend | `npm.cmd run typecheck`、`npm.cmd run test` | 类型检查通过，15 个文件 62 通过，含新增 3 项 |
| frontend | `npm.cmd run lint`、`npm.cmd run build` | 无 lint 警告，1667 模块构建成功。主 JS 2165.58 kB，gzip 686.04 kB，Vite 仍提示超过 500 kB |

| 必验项 | 证据 |
|---|---|
| 多对多、别名、组合条件和分页 | TestCatalogMySQL 创建三件设备各关联三个动作，含草稿，另有独立徒手动作。两件发布，size=1 共两页，首项和内部结果一致。草稿别名、错误部位和字面百分号未命中。Chromium 另验 13 条，前端第二页仅一条。Python ToolExecutor 经真实内部 HTTP 同条件 limit=5 第三页得到 3 条且动作 ID 一致，另查到问题中的徒手动作名，Go 路由另验别名 |
| 权限、文件和审计 | 普通角色写器械和动作均 403，缺内部密钥 403。本人 food_image 被拒，equipment_image 可用于步骤图。文件引用检查为真，最后一件设备转草稿后公开图片授权为假。查库成功记录 exercise.update。原有跨用户文件测试通过 |
| 替代和下架 | 无器械得 1 项，提供设备得 2 项，排除次要肌群得空及原因。非法字段或空请求对象 null 返回 400。下架器械后用户与内部详情 404，总数 2 → 1。动作转草稿后别名搜索 0，已下架原动作无候选 |
| 缓存 | 另设 LEFIT_REDIS_URL 指向临时回环 RESP 替身，运行 `go test ./internal/equipment/... -run 'TestPublishedReads|TestCatalogMySQL' -count=1 -v`，两项通过。第二轮仅跑 TestCatalogMySQL，模拟 10 次 INCR 全失败，观察到列表缓存命中，下架断言仍通过。依赖同事务更新的 MySQL 版本。此项未运行真实 Redis |
| 历史计划 | MySQL 插入本人已采纳、仅有别名和未知名的计划。下架前命中，另一用户不可读，下架后两名称保留，原 JSON 深比较一致。TestCatalogSnapshots 验证优先名称、别名歧义及 ID 快照。Vue 实测旧名称可显示、没有失效链接 |
| 桌面交互 | Playwright 驱动 1440×960 无头 Chromium 加载 Vite 产物，临时 Go test overlay 提供真实 Gin 路由和隔离 MySQL。合成动作转发布、新建器械并关联、填写步骤及资料来源、发布。用户侧注入一次 502 后点重试，按分类、胸肌及动作别名回车检索，刷新、详情、查询徒手候选、排除肱三头肌得空、站内返回与浏览器返回，随后 API 下架、刷新、重置及标准动作切换均通过。登录刷新和身份为测试替身，未发布教学种子 |

开发中修复了 JSON null 导致无关器械误命中、编辑已发布器械存草稿仍公开、器械图用途未限定、模板表达式解析、测试预期的内部鉴权状态码以及 Python 行长问题。重编浏览器夹具时主动结束旧监听进程，最终夹具正常退出。临时 MySQL 已正常关闭。

## 变更文件与复用入口

根目录无 Git，以 SHA-256 对照前后清单。以下按相对目录列出，不计构建物、解释器缓存及临时验收夹具。

| 目录 | 新增或修改 |
|---|---|
| backend-go/migrations | 000015_catalog.up.sql、000015_catalog.down.sql |
| backend-go/cmd | api/main.go、catalog/main.go |
| backend-go/internal/equipment | router.go、internal_router.go、internal_handler.go、catalog_test.go、dto/dto.go、handler/handler.go、handler/catalog.go、model/equipment.go、model/catalog.go、repository/equipment_repo.go、repository/catalog.go、service/service.go、service/catalog.go、service/service_test.go |
| backend-go/internal | file/repository/repository.go、middleware/audit.go、plan/service/service.go、plan/service/catalog.go、plan/service/catalog_test.go |
| ai-service/app | agents/pipeline.py、agents/plan.py、agents/tools.py、clients/go_internal.py、prompts/exercise_guide.md、prompts/training_plan.md、rules/engine.py、schemas/plan.py |
| ai-service/tests | test_catalog.py、test_professional_pipeline.py |
| frontend/src | api/equipment.ts、types/equipment.ts、types/trainingPlan.ts、router/index.ts、components/equipment 下的 EquipmentCard.vue、ExercisePanel.vue、ExercisePanel.test.ts |
| frontend/src/views | admin/AdminEquipmentEditView.vue、admin/AdminEquipmentView.vue、admin/AdminExercises.vue、user/EquipmentListView.vue、user/EquipmentDetailView.vue |
| 文档 | README.md、docs/architecture.md、docs/data-model.md、docs/phase-12-acceptance.md |

后续可复用 Go 的 `model.Muscles`、`Service.Exercises`、`service.Alternatives`、计划服务 `WithCatalog` 和前端 `ExercisePanel.vue`。使用已发布动作目录核对 ID，保留未知名称供后续手动记录。无需复制动作词表或改变既有姿态规则。

## 限制与复验

- 未实测真实登录刷新、Redis、OSS/STS、跨域上传、签名到期、远端删除、外部模型、真实姿态动作、生产部署或大目录压测。步骤图按序号保存，真实传图需用授权测试账号和图片复验。单独上传后移出的步骤图未增加自动清理任务。
- 上下架对后续服务请求生效。已打开页面须刷新，已签发的 OSS 地址可能在有效期内继续可用。动作目录当前整体加载，数据量增大后需评估检索及分页性能。匹配依赖管理员一致填写模式和肌群。
- 在获准环境按 README 启动并检查版本 15。将 LEFIT_REDIS_URL 指向独立测试 Redis 后重跑上述缓存用例。用两个测试账号按开头路径上传封面与步骤图、验证下架后新签名被拒、跨用户文件不可引用。用测试模型核对动作指导为空时会说明资料不足。不要在记录中粘贴密钥、签名或私人素材。
