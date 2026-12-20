# 错误码登记

规范性来源：`01 §01.3.3`。本文件在阶段 09 由 `09 §09.5` 接管维护；`error_key` 发布后不得改名，新增或调整必须同步本表与 `v2-需求追溯矩阵.md`。

| code | error_key | HTTP | 含义 |
|---|---|---|---|
| 1001 | AUTH_INVALID_INPUT | 400 | 请求参数校验失败，`data.fields` 为字段级错误 |
| 1002 | AUTH_INVALID_CREDENTIALS | 401 | 用户名或密码错误 |
| 1003 | AUTH_TOKEN_INVALID | 401 | 访问令牌无效 |
| 1004 | AUTH_TOKEN_EXPIRED | 401 | 访问令牌已过期 |
| 1005 | AUTH_REFRESH_INVALID | 401 | 刷新令牌无效或已过期 |
| 1006 | AUTH_REFRESH_REUSED | 401 | 刷新令牌被重复使用，全族已撤销 |
| 1007 | AUTH_ACCOUNT_DISABLED | 403 | 账号已被禁用 |
| 1008 | AUTH_FORBIDDEN | 403 | 无权访问该资源 |
| 1009 | AUTH_USERNAME_TAKEN | 409 | 历史码，公开注册现用 1017 |
| 1010 | AUTH_EMAIL_TAKEN | 409 | 历史码，公开注册现用 1017 |
| 1011 | AUTH_LOGIN_RATE_LIMITED | 429 | 登录尝试超过来源、来源与标识组合或全局限额，响应含 `Retry-After` |
| 1012 | AUTH_REGISTER_RATE_LIMITED | 429 | 注册请求超过来源或全局限额，响应含 `Retry-After` |
| 1013 | AUTH_ORIGIN_REJECTED | 403 | Origin 或 Referer 来源不在白名单，或刷新、退出缺少两者 |
| 1014 | AUTH_TERMS_REQUIRED | 400 | 缺少注册或补确认必需项目，逐项主动确认后再提交 |
| 1015 | AUTH_TERMS_CHANGED | 409 | 版本过期、未知确认类别或 USER 有待确认项。重新获取公开配置及本人待确认项，展示变化后重新勾选，不自动重放 |
| 1016 | AUTH_BODY_TOO_LARGE | 413 | 登录、注册超过 8192 字节。网关先拒绝超过 1 MiB 的请求时沿用 2008 |
| 1017 | AUTH_REGISTRATION_CONFLICT | 409 | 用户名或邮箱组合不可用，不指出冲突字段 |
| 2001 | PROFILE_NOT_COMPLETED | 409 | 尚未完成首次健身档案 |
| 2002 | PROFILE_CONDITION_NOT_FOUND | 404 | 伤病记录不存在或不属于当前用户 |
| 2003 | EQUIPMENT_NOT_FOUND | 404 | 器械不存在或未发布 |
| 2004 | EQUIPMENT_CATEGORY_NOT_FOUND | 404 | 器械分类不存在 |
| 2005 | EQUIPMENT_CATEGORY_IN_USE | 409 | 分类下仍有器械，不能删除 |
| 2006 | FILE_NOT_FOUND | 404 | 文件不存在或无权访问 |
| 2007 | FILE_TYPE_NOT_ALLOWED | 400 | 文件真实类型不是 JPEG/PNG |
| 2008 | FILE_TOO_LARGE | 413 | 文件超过大小限制 |
| 2009 | ADMIN_TARGET_NOT_USER | 409 | 启停目标不是普通用户或不存在 |
| 2010 | ADMIN_CANNOT_DISABLE_SELF | 409 | 管理员不能禁用自己 |
| 2011 | INJURY_STATUS_INVALID | 409 | 伤病声明与现有 active 记录冲突 |
| 2012 | EQUIPMENT_CATEGORY_NAME_TAKEN | 409 | 分类名称已存在 |
| 2013 | CHAT_SESSION_NOT_FOUND | 404 | 会话不存在或不属于当前用户 |
| 2014 | CHAT_MESSAGE_CONFLICT | 409 | 同一 message_id 被不同内容或会话复用 |
| 2015 | CHAT_GENERATION_LIMIT | 429 | 会话、用户或全局生成并发已满，建议 3 秒后重试 |
| 2016 | CHAT_SESSION_ARCHIVED | 409 | 已归档会话不能发送消息 |
| 2017 | CHAT_INVALID_CURSOR | 400 | 消息游标非法 |
| 2018 | CHAT_MESSAGE_IN_PROGRESS | 409 | 同一 message_id 仍在生成 |
| 2019 | KNOWLEDGE_DOCUMENT_NOT_FOUND | 404 | 知识文档不存在 |
| 2020 | KNOWLEDGE_VERSION_NOT_FOUND | 404 | 知识文档版本不存在 |
| 2021 | KNOWLEDGE_VERSION_NOT_READY | 409 | 该版本尚未完成索引，不能发布 |
| 2022 | KNOWLEDGE_TASK_NOT_FOUND | 404 | 索引任务不存在 |
| 2023 | KNOWLEDGE_TASK_NOT_FAILED | 409 | 只有失败的索引任务可以重试 |
| 2024 | KNOWLEDGE_FILE_TYPE_NOT_ALLOWED | 400 | 仅支持 PDF、TXT 或 Markdown 文档 |
| 2025 | KNOWLEDGE_FILE_TOO_LARGE | 413 | 知识文档超过大小限制 |
| 2026 | FILE_PRESIGN_LIMIT | 429 | 上传凭证或签名 URL 签发超过限流或每日配额 |
| 2027 | FILE_UPLOAD_INVALID | 400 | 文件确认阶段校验失败（元数据、图片信息或文档解析） |
| 2028 | FILE_NOT_CONFIRMED | 409 | 文件尚未完成确认，不能读取或使用 |
| 2029 | TRAINING_PLAN_NOT_FOUND | 404 | 训练计划不存在或不属于当前用户 |
| 2030 | FOOD_CHECKIN_NOT_FOUND | 404 | 饮食打卡不存在或不属于当前用户 |
| 2031 | FOOD_RECOGNITION_EXPIRED | 410 | 识别令牌过期、无效、非当前预览、追问未完成或已消费。重新识别后再确认 |
| 2032 | FOOD_ITEM_LAYOUT_INVALID | 400 | 贴纸排版坐标或缩放参数不合法 |
| 2033 | FOOD_STICKER_NOT_FOUND | 404 | 贴纸不存在、不属于当前用户或与原图不匹配 |
| 2034 | FOOD_STICKER_NOT_FAILED | 409 | 只有失败的贴纸可以重试 |
| 2035 | FOOD_IMAGE_REQUIRED | 400 | 缺少原图、识别结果或确认项 |
| 2036 | FOOD_STICKER_QUOTA_EXCEEDED | 429 | 今日贴纸生成次数已达上限 |
| 2037 | FILE_IN_USE | 409 | 文件仍被聊天、打卡或其他业务记录引用 |
| 2038 | POSE_SESSION_NOT_FOUND | 404 | 姿态会话不存在或不属于当前用户 |
| 2039 | POSE_SESSION_NOT_ACTIVE | 409 | 姿态会话已结束或超时，不能继续上报 |
| 2040 | POSE_EVENT_SEQ_CONFLICT | 409 | 同一 `seq` 的上报内容摘要不一致 |
| 2041 | POSE_EVENT_INVALID | 400 | 姿态事件字段、规则代码、视角支持范围或严重级别不合法 |
| 2042 | POSE_RULE_CONFIG_NOT_FOUND | 409 | 姿态规则配置不存在或没有已发布版本 |
| 2043 | POSE_RULE_CONFIG_IMMUTABLE | 409 | 只有草稿规则版本可以修改 |
| 2044 | POSE_REPORT_NOT_FOUND | 404 | 姿态报告不存在或不属于当前用户 |
| 2045 | CHAT_RATE_LIMITED | 429 | 聊天请求超过用户限流，响应含 `Retry-After` |
| 2046 | POSE_EVENT_RATE_LIMITED | 429 | 姿态事件上报超过会话限流，响应含 `Retry-After` |
| 2047 | JOURNAL_CONFLICT | 409 | 日页已存在或版本不符。保留本地修改，用户确认后重新加载，禁止盲目重试覆盖 |
| 2048 | WORKOUT_CONFLICT | 409 | 已有未结束训练、版本过期、重复导入、未明确合并、报告不完整或状态不允许。保留待核对的输入，重新加载本人当前记录 |
| 2049 | DAILY_STATE_CONFLICT | 409 | 所选日期的问卷版本过期，或声明饮食完整性时食物版本已变化。核对本地输入后，重新读取本人当日状态再提交 |
| 2050 | CYCLE_CONFLICT | 409 | 已有活动周期、排期冲突、建议或版本过期、已开始或需暂停。刷新本人周历后核对 |
| 2051 | MEMORY_CONFLICT | 409 | 授权关闭、授权或内容版本过期、重复令牌冲突。重新读取本人记忆后核对 |
| 2052 | MEMORY_FULL | 409 | 已保存 200 条有效记忆 |
| 2053 | MEMORY_EMPTY | 400 | 所选日期范围没有可保存的摘要事实 |
| 3001 | AI_CAPABILITY_NOT_AVAILABLE | 409 / SSE 200 | 服务端暂停该 AI 功能，仍可查看历史或手动记录 |
| 3002 | AI_UPSTREAM_TIMEOUT | 504 | 模型或 Python 上游超时 |
| 3003 | AI_UPSTREAM_ERROR | 502 | 模型供应商或 Python 服务错误 |
| 3004 | AI_INVALID_OUTPUT | 502 / SSE 200 | 内容、安全、格式、来源或审核版本未通过检查 |
| 3005 | AI_CONFIG_MISSING | 503 | 模型密钥或必要配置缺失 |
| 3006 | AI_ROUTING_FAILED | 502 | 意图路由失败 |
| 3007 | AI_EMBEDDING_FAILED | 502 | Embedding 服务失败或维度不一致 |
| 3008 | AI_RETRIEVAL_FAILED | 502 | PostgreSQL/pgvector 检索链路失败 |
| 3009 | AI_INDEX_FAILED | 502 | 知识文档解析、分块或索引失败，或私有记忆同步失败 |
| 3010 | AI_VISION_FAILED | 502 | 视觉模型调用或输出解析失败 |
| 3011 | AI_VISION_NO_FOOD | 422 | 图片中没有可识别的食物 |
| 3012 | AI_STICKER_RENDER_FAILED | 502 | Python 贴纸渲染失败 |
| 3013 | AI_IMAGE_INVALID | 400 | 图片解码、格式或尺寸校验失败 |
| 4001 | SYSTEM_INTERNAL | 500 | 系统内部错误，不返回堆栈与上游原文 |
| 4002 | SYSTEM_NOT_READY | 503 | 依赖未就绪（如数据库不可用） |
| 4003 | SYSTEM_NOT_FOUND | 404 | 请求的资源或路由不存在 |
| 4004 | FILE_STORAGE_UNAVAILABLE | 503 | OSS、STS 或文件校验依赖暂时不可用 |
| 4005 | FOOD_STICKER_RENDER_FAILED | 记录态 | 贴纸派生失败，前端回退显示原图；不阻断打卡 |
| 4006 | SYSTEM_SHUTTING_DOWN | 503 | 服务正在优雅关闭，拒绝新请求 |
| 4007 | INTERNAL_RATE_LIMITED | 429 | 内部接口超过共享密钥维度限流，响应含 `Retry-After` |
| 4008 | SYSTEM_RATE_LIMITED | 429 | 网关、哈希或业务资源预算不足，等待 Retry-After 秒后手动重试 |

## 阶段 19 引用追问

沿用原错误表。400 / 1001 AUTH_INVALID_INPUT 覆盖引用格式、资源不可用、无归属、报告降级、器械下架、版本或键过期，字段为 resource 时重新加载原页。统一提示避免暴露他人的资源是否存在。相同 UUID 更换有效引用会返回 409 / 2014 CHAT_MESSAGE_CONFLICT。角色、会话和生成限流保持不变。流中依据与所选记录不符或不应有结构化写入时使用 3004 AI_INVALID_OUTPUT。已开始的 SSE 用 error 事件报告失败。

## 阶段 21 重试约定

登录时不存在、密码错误、账号停用统一 401 / 1002。会话续期及已登录鉴权仍可返回 403 / 1007。429 的 Retry-After 为向上取整的秒数，表示建议重试间隔。限流服务异常返回 503 / 4002。开流前按 JSON 处理，开流后的失败沿用 SSE error 终态。详见[示例及验收](phase-21-acceptance.md)。

## 阶段 22 分项授权

|code|error_key|HTTP|处理|
|---|---|---|---|
|1018|PRIVACY_REQUIRED|403|缺少用途、依赖或服务未开放。允许跳过，在分项授权页查看，不自动开启。|
|1019|PRIVACY_CHANGED|409|版本或状态已变化。重新 GET /api/v1/privacy 并由本人选择，禁止自动重放。|

未知字段或非法动作使用 1001，条款待确认沿用 1015，过期视觉预览沿用识别过期错误。[接口示例](phase-22-acceptance.md)

## 阶段 23 安全审核

请求未开流时按 HTTP 状态处理，已开流只读 error 终态。3001 表示能力停用，3002 表示上游超时，3003 表示上游故障，3004 表示安全或格式拒绝。禁止将上游原文作为错误详情。危急问题可直接返回成功的 rule 求助提示，不调用模型。低置信度识别未确认 reviewed、来源与营养目标不匹配、未审核或失效的计划均拒绝写入，按 400 / 1001 处理。相同消息 UUID 改发其他问题仍为 409 / 2014。参考[接口示例与验收记录](phase-23-acceptance.md)。

## 阶段 24 · 数据权利

| HTTP | code | error_key | 处理 |
| --- | --- | --- | --- |
| 409 | 1020 | RIGHTS_CONFLICT | 工单重复、流转不符、记录不属于本人或已不存在、下载已失效或不属于本人。刷新本人进度，必要时重新申请 |
| 409 | 1021 | RIGHTS_REVIEW | 关联或命名空间异常，注销未提交，联系运营者复核 |
| 400 / 401 / 403 | 1001 / 1002 / 1008 | AUTH_INVALID_INPUT / AUTH_INVALID_CREDENTIALS / AUTH_FORBIDDEN | 核对字段、确认动作、当前密码及身份。旧登录态单独按 1003 等认证错误处理 |
| 429 | 4008 | SYSTEM_RATE_LIMITED | 服从 Retry-After，不要自动重放敏感操作 |

下载发送开始后被中断、撤销或过期时可能已收到部分字节，必须检查 JSON 可完整解析且 data.complete 为 true。下载任务、注销进度及管理流转见[阶段 24 接口](phase-24-acceptance.md)。

## 阶段 25 入口与运维错误

沿用 /api/v1 与 X-Request-ID。GET /api/v1/public/site 无需登录。只读 versions 并展示对应文本，逐项确认后再 POST /api/v1/users/me/confirmations，例如仅隐私政策过期时提交 `{"confirmations":{"privacy":"2026-12-19.25"}}`。旧版本 409 AUTH_TERMS_CHANGED 需重取并重新确认。授权另走 /api/v1/privacy，既有分项授权版本不变。

正式网关域名不匹配返回 421，内部路径 /internal/ 返回 404，均不可依赖 JSON。网关 413 FILE_TOO_LARGE 表示请求超过 1 MiB，减少正文或使用已授权的 OSS 直传。网关 429 SYSTEM_RATE_LIMITED 按 Retry-After 等待后手动重试。上游限流保留原有业务码与等待值。健康探针 /gateway-health 仅供网关容器本地回环访问。

运维脚本的 CHECK 表示相应键缺失、冲突或格式不合要求。ARCHIVE_CAPACITY_LOW 时保留未归档分段并扩容。ARCHIVE_CHECK_FAILED 时隔离损坏段，核对权限、密钥代次和独立清单后恢复。以上均不向客户端提供日志下载。

