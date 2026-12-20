# 数据模型与存储边界

> 更新于 2026-12-15。MySQL 结构以 `backend-go/migrations/*.up.sql` 为准；PostgreSQL 结构以 `ai-service/migrations/0001_kb_chunks_v1.up.sql` 为准。

## 1. 存储归属

| 存储 | 所属 | 内容 |
|---|---|---|
| MySQL 8 | Go | 用户/角色/令牌、档案、器械、文件元数据、会话与消息、知识文档元数据与索引任务、训练计划、逐组训练与更正版本、饮食打卡、姿态会话与报告、规则版本、审计 |
| PostgreSQL 16 + pgvector | Python | 公共 `kb_chunks_{version}` 存知识分块和索引，私有 `personal_memory_v1` 单独存个人派生索引 |
| Redis DB 0 | Python | LangGraph checkpoint（需 RediSearch，使用 `redis-stack-server`） |
| Redis DB 1 | Go | 业务缓存、限流、生成并发占位 |
| Redis DB 2 | Python | 检索结果缓存、Embedding 缓存 |
| 阿里云 OSS | 文件 | 原图、贴纸派生图、器械图片、知识文档；数据库只保存 `object_key` |

## 2. 账号与档案

| 表 | 关键字段 | 关键约束/索引 |
|---|---|---|
| `users` | `id`、`username`、`email`、`password_hash`、`status` | `uq_users_username`、`uq_users_email`、`idx_users_status` |
| `roles` | `id`、`code`（USER/ADMIN） | `uq_roles_code` |
| `user_roles` | `user_id`、`role_id` | 联合主键；外键级联删除用户、限制删除角色 |
| `refresh_tokens` | `user_id`、`token_hash`、`expires_at`、轮换/撤销字段 | `uq_refresh_tokens_hash`、`idx_refresh_tokens_user_id`、`idx_refresh_tokens_expires_at` |
| `user_profiles` | 性别、出生年份、身高/体重、体脂率、目标体重、经验、目标、每周天数、单次时长、器械/场地、热量/蛋白目标、`sticker_style` | 主键 `user_id`；`sticker_style` 默认 `pixel` |
| `user_body_metrics` | `user_id`、体重、体脂率、`recorded_at` | `idx_body_metrics_user_recorded (user_id, recorded_at, id)`，保留时间序列 |
| `user_conditions` | 部位、描述、`status`（active/recovered）、限制动作关键词、医生建议摘要 | `idx_conditions_user_status (user_id, status, id)`；伤病“未确认”与“无伤病”是不同状态 |

## 3. 文件与器械

| 表 | 关键字段 | 关键约束/索引 |
|---|---|---|
| `files` | `owner_user_id`、`object_key`、`kind`、`purpose`、`variant`、`parent_file_id`、`sticker_style`、`style_version`、`size_bytes`、`status`、`error_key`、`width`、`height`、`sha256`、`sticker_low_confidence`、`sticker_attempts`、`sticker_next_attempt_at`、`sticker_lease_expires_at`、`deleted_at` | `uq_files_object_key`；`idx_files_owner`；`idx_files_status_created`；`idx_files_parent_variant`；`idx_files_sticker_claim`；`uq_files_sticker_variant (parent_file_id, variant, sticker_style, style_version)` |
| `equipment_categories` | 名称、排序 | `uq_equipment_categories_name`、`idx_equipment_categories_sort` |
| `equipment` | 分类、名称、简介、图片 `image_file_id`、使用步骤、旧目标肌群 `target_muscles`、`guide` JSON（别名、标准肌群、准备与调节、步骤图 ID、来源）、常见错误、注意事项、发布状态 | `idx_equipment_status_category`、`idx_equipment_category`、`idx_equipment_image_file`；图片外键限制删除 |
| `exercises` | `id`、名称、别名、主次肌群、`bodyweight`、`pattern`、教学步骤、资料来源、状态 | 000015 新增。`seed_key` 与 `pose_code` 各自可空且唯一，只有三种既有姿态码。标准动作 ID 与器械 ID 分开 |
| `equipment_exercises` | `equipment_id`、`exercise_id` | 联合主键，器械删除时级联移除关系，动作删除受限 |
| `catalog_revision` | 单行 `id=1`、`token` | 发布可见性、关联或资料变化与缓存版本在同一事务提交 |
| `admin_audit_logs` | 操作人、对象类型/ID、动作、时间、结果 | `idx_audit_target`、`idx_audit_actor`、`idx_audit_action` |

- `object_key` 由服务端按 `{env}/{userId}/{yyyy}/{MM}/{uuid}.{ext}` 生成；数据库不保存公开 URL 或签名 URL。
- 贴纸派生唯一键保证同一原图、同一风格、同一 `style_version` 只生成一份；`style_version` 同时绑定渲染参数与权重版本。

## 4. 聊天与知识库

| 表 | 关键字段 | 关键约束/索引 |
|---|---|---|
| `chat_sessions` | `user_id`、`thread_id`、标题、置顶/归档、最后消息摘要、更新时间 | `uq_chat_sessions_thread`、`idx_chat_sessions_user_list` |
| `chat_messages` | `session_id`、`user_id`、`message_id`（客户端 UUID）、`role`、`content`、`image_file_id`、`status`（streaming/completed/cancelled/failed）、`intent`、`error_key`、token 用量、耗时、`reply_to_message_id` | `uq_chat_messages_message_id`、`idx_chat_messages_session_cursor (session_id, id)`、`idx_chat_messages_user_status`、`idx_chat_messages_image_file` |
| `chat_message_sources` | `message_id`、`source_type`、`source_id`、`doc_id`、`section_path`、标题、片段、分数 | `idx_chat_sources_message`、`idx_chat_sources_ref` |
| `knowledge_documents` | `doc_id`、标题、状态、创建人 | `uq_knowledge_documents_doc_id`、`idx_knowledge_documents_status` |
| `knowledge_document_versions` | `document_id`、版本、`file_id`、发布状态 | `uq_knowledge_versions_doc_version`、`idx_knowledge_versions_document` |
| `knowledge_index_tasks` | `doc_id`、`doc_version`、状态 `pending/processing/succeeded/failed`、重试次数、下次尝试、租约、最后错误摘要 | `uq_knowledge_tasks_doc_version`、`idx_knowledge_tasks_claim (status, next_attempt_at, id)` |
| `knowledge_base_state` | 知识库版本号（发布/下架/删除时递增，用于检索缓存失效） | 单行 |

### 4.1 阶段 18 聊天依据

不新增表或列。chat_messages.structured_result 兼容旧结构。含依据或追问的消息以 format 等于 chat.v1 的对象存储，包含 structured、evidence、needs_clarification、clarification_question。Go 向旧客户端展开原 structured，另外返回可选 evidence。无结构的回顾和调课不生成 training_plans。原 chat 消息来源表只保存公共命中。

依据包含记录类别、日期窗口、短摘要和可选姿态报告编号，属于该用户当时的聊天快照。原记录更正、删除和撤回记忆授权不会追溯删除已生成的聊天。再次点击入口受当前权限和最新记录限制。保留消息的回退步骤见[阶段 18 验收](phase-18-acceptance.md)。

## 5. 训练计划、打卡与姿态

阶段 12 继续使用 `training_plans.plan_json` 的 1.0 结构。`days[].exercises[].exercise_id` 为可选正整数，`equipment_id` 保留原含义。名称始终按计划快照显示。读取旧计划时只在响应中补充唯一匹配的已发布动作，详见[阶段 12 验收](phase-12-acceptance.md)。

| 表 | 关键字段 | 关键约束/索引 |
|---|---|---|
| `training_plans` | `user_id`、`assistant_message_id`、目标、周期、分化、每日动作 JSON、进阶规则、采纳状态/时间 | `uq_training_plans_assistant_message`、`idx_training_plans_user_list`、`idx_training_plans_user_adopted` |
| `journal_pages` | `user_id`、上海日 `journal_date`、`body`、`draft`、`mood`、`theme`、`version` | 000014 新增，按人和自然日唯一，整页乐观锁 |
| `journal_layers` | `page_id`、`layer_id`、可空 `checkin_id`、`file_id`、`content`、`style`、x/y、scale、rotation、z_index | 页内稳定 ID，引用本人原图或纯文字，来源打卡删除级联。清理器保留已引用的原图及派生风格 |
| `journal_polishes` | `user_id`、`journal_date`、`digest`、`result` | 前三项组成主键。可空结果用于防止超时后重复调用。无原图、签名地址、请求短句或正文专列，结果可能含私人文字 |
| `food_previews` | 原图 `file_id`、`user_id`、`session_id`、递增 `revision`、`consumed` | 000013 新增。原图主键，每次重新识别换会话，令牌及营养内容不落在本表 |
| `food_checkins` | `user_id`、`request_id`（幂等）、餐次、`occurred_at`、`checkin_date`（服务端按 `Asia/Shanghai` 派生）、总热量/宏量区间、`original_file_id`（手动录入为 NULL） | `uq_food_checkins_request (user_id, request_id)`、`idx_food_checkins_user_date`、`idx_food_checkins_user_time`；检查约束保证区间合法性 |
| `food_checkin_items` | 名称、`category`（food/non_food）、`sticker_file_id`、份量、区间营养、置信度、来源（recognition/user_corrected/manual）、排版 `position_x/y`、`scale`、`rotation`、`z_index` | `idx_food_checkin_items_checkin`、`idx_food_checkin_items_sticker`；检查约束：`non_food` 不得有营养值、坐标 0–1、`scale > 0` |
| `training_cycles` | 本人、已采纳计划、起止日期、每周训练日、计划分钟、结束时间 | 000019 新增，生成列 active_owner 唯一，结束后保留 |
| `cycle_slots` | 周期、原周期周和模板日、日期、目标 JSON、状态、版本、训练 ID | 周期内日期唯一，关联训练唯一。改期保留原模板周，启动后目标冻结 |
| `cycle_events` | 周期、安排、操作、结果版本、差异和证据 JSON、时间 | 通过周期校验用户，按周期和 ID 查询。拒绝不改版本，撤销追加新记录，见[阶段 16](phase-16-acceptance.md) |
| `workouts` | 用户、可空计划及版本、周期周、模板日、上海开始日、状态、暂停毫秒、休息截止时间、反馈、版本与结果 | `uq_workout_retry(user_id,start_key)`，`uq_open_owner` 限制一场进行或暂停，按用户、状态、开始日和 ID 查询 |
| `workout_moves` | `workout_id`、原目标 JSON、实际动作及器械编号和名称、替换原因、休息秒数 | 按动作 ID 和实例查历史。无 ID 时仅匹配同名无 ID 动作 |
| `workout_sets` | 稳定组 ID、动作实例、完成状态、实际重量、次数、秒数、RPE、徒手、热身、来源 `pose_session_id` 与 `pose_set_index` | 000017 增加来源组号，唯一键 `uq_pose_import(pose_session_id,pose_set_index)`。手填来源为 NULL，显式更正保留已导入来源 |
| `workout_revisions` | 结束或更正时的实例和组快照、创建时间 | 联合主键 `(workout_id, version)`，不重复参与统计，见[阶段 13](phase-13-acceptance.md) |
| `daily_states` | 上海日期、manual 来源、answers JSON、可空 diet_complete、food_version、version、updated_at | 000018 新增，主键 (user_id,state_date)。问卷区分未填、显式无、零值。饮食声明与当前食物摘要不一致时按未知处理。只存输入，统计与规则版本随读取返回，见[阶段 15](phase-15-acceptance.md) |
| `pose_sessions` | 可空的 `workout_id`、`move_id`（000017），动作、视角、`rule_version`、起止时间、状态、总次数、有效时长、`planned_duration_ms`（仅平板）、质量分、`data_status` | `idx_pose_sessions_user_list`、`idx_pose_sessions_user_action`、`idx_pose_sessions_status_started`；平板计划时长 10–600 秒。关联创建和导入均校验本人、动作实例及已发布姿态码 |
| `pose_session_sets` | `session_id`、`set_index`、次数、最低角度、时长 | `uq_pose_session_sets_session_set` |
| `pose_rep_events` | `session_id`、`set_index`、`rep_index`、`min_angle`、时长、`hit_high`、`issue_codes` | `uq_pose_rep_events_session_set_rep`；质量分有效次数率/幅度达标率唯一数据来源 |
| `pose_issue_events` | `code`、`severity`、`started_at_ms`、`duration_frames`、组/次 | `idx_pose_issue_events_session_code`、`idx_pose_issue_events_session_set` |
| `pose_event_batches` | `session_id`、`seq`、`payload_sha256`、计数汇总 | `uq_pose_event_batches_session_seq`，用于上报幂等与缺包检测 |
| `pose_reports` | `session_id`、`stats_json`、`ai_comment`、`model_name`、`data_status` | `uq_pose_reports_session`；`degraded` 报告不保存完整质量分 |
| `pose_rule_configs` | 动作、版本、`config_json`、状态 `draft/published/archived`、发布时间、创建人 | `uq_pose_rule_configs_action_version`、`idx_pose_rule_configs_action_status`；已发布版本不可原地修改 |

000018 新增 `idx_pose_user_started(user_id,started_at)`，用于跨动作取本人 14 个自然日的报告。完整有分的报告才累计问题事件。降级、过期和完整无分分别保留可用性信息。

## 6. PostgreSQL 检索表

表名 `kb_chunks_{KB_TABLE_VERSION}`，默认 `kb_chunks_v1`：

| 字段 | 类型 | 说明 |
|---|---|---|
| `chunk_id` | TEXT PK | `{doc_id}:{doc_version}:{chunk_index}`，确定性生成 |
| `doc_id` / `doc_version` | TEXT / INT | 文档与版本 |
| `section_path` | TEXT | 章节路径 |
| `chunk_index` | INT | 块序号 |
| `source_name` | TEXT | 来源名称 |
| `published_at` | BIGINT | 发布时间 |
| `tags` | TEXT | 标签 |
| `text` | TEXT | 原文，逐字保存，用于引用回填 |
| `text_seg` | TEXT | jieba 分词后空格连接，仅服务全文检索 |
| `tsv` | TSVECTOR | `to_tsvector('simple', text_seg)` |
| `dense` | VECTOR(1024) | Embedding 向量 |
| `created_at` | TIMESTAMPTZ | 写入时间 |

索引：HNSW `USING hnsw (dense vector_cosine_ops) WITH (m=16, ef_construction=200)`；GIN `USING gin (tsv)`；`(doc_id, doc_version)` 普通索引。维度或模型变更时新建 `_v2` 表全量重建，不在同一表混写不同维度。

### 6.1 个人记忆与任务（阶段 17）

| 表 | 字段与约束 |
|---|---|
| MySQL memory_settings | user_id 主键，enabled 和 consent 表示是否授权及授权代数。缺行等同关闭、版本 0 |
| MySQL memories | id 主键，(user_id, source, source_id) 唯一。date_from、date_to 均含边界。content 与 cycle_versions 保存摘要和可追溯周期版本。删除时清空内容，保留去重键和版本 |
| 同行任务字段 | consent、version、deleted、dirty、state、attempts、due。按 (state,due) 领取。更新同一来源时合并未完成任务，按版本和尝试次数条件回写 |
| PostgreSQL personal_memory_v1 | (user_id,id) 主键，consent、version、source、date_from、date_to、tsv、dense vector(1024)。含用户与时间索引、全文 GIN、强制行级策略。清理后仅保留主键和版本，原短句只在 Go 事实侧保存 |

检索使用独立表，用户有效记录上限 200，先过滤版本和归属再精确计算余弦距离。没有个人 Redis 键或公共向量缓存副本。数据库连接以事务局部设置 `lefit.owner` 标注账号。普通角色受行级策略约束，超级用户或 BYPASSRLS 角色仍需依靠显式 SQL 归属过滤及 Go 复核。PG 连接应使用无旁路权限的运行角色。迁移和保留范围见[阶段 17](phase-17-acceptance.md)。

## 7. Redis 键空间与生命周期

- Go 缓存 key 与 TTL：器械分类/列表 5 分钟、详情 10 分钟、档案上下文快照 60 秒；检索 key 由 `04` 定义（归一化 query 哈希 + 知识库版本），TTL 30 分钟。
- 限流与生成并发占位使用 Redis；生成占位在取消、超时和连接断开时释放。
- Python checkpoint 绑定服务端生成的 `thread_id` 与用户/会话；删除会话后异步清理。
- 不缓存权限判定和一次性令牌；缓存击穿使用 `singleflight`，不使用随机过期时间。

## 8. 隐私与归属

- 所有私有资源查询必须按当前 `user_id` 过滤；管理员默认不能浏览用户私人聊天、原始食物图片、贴纸派生图或姿态明细。
- 文件读取只经短时签名 URL；bucket 私有，禁止公开读与静态网站托管。
- 日志不包含密码、令牌、Cookie、手机号、绝对路径、object key、签名 URL、OSS 凭证、原始图片或贴纸派生图。

## 9. 桌面整合（阶段 19）

MySQL 保持 000020，PG 保持 kb_chunks_v1 与 personal_memory_v1。首页卡片均为读取结果。训练有效组取 daily 的已结束训练口径，图层、姿态报告和计划目标不累加。journal_pages.id 通过日页外层 page_id 返回，0 表示尚未保存，写入仍以身份、日期和 version 定位。

带引用的用户消息在 chat_messages.structured_result 使用 {"format":"chat.v1","reference":"<SHA-256 十六进制>"}。摘要对规范化后的引用 JSON 计算，包含类型、ID 及适用的版本或提案键，用于 UUID 冲突判定。原始提案键与手帐正文不写入该字段。助手消息沿用阶段 18 依据包装。历史问答会保留已生成的文字，源记录变化或撤销记忆授权不会清除既有问答。端内草稿保存在组件内存。
