package apperr

import (
	"errors"
	"fmt"
	"time"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type Error struct {
	Code       int
	Key        string
	Message    string
	HTTPStatus int
	RetryAfter time.Duration
	Fields     []FieldError
	cause      error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Key, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Key, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

func (e *Error) WithCause(err error) *Error {
	clone := *e
	clone.cause = err
	return &clone
}

func (e *Error) WithFields(fields []FieldError) *Error {
	clone := *e
	clone.Fields = fields
	return &clone
}

func (e *Error) WithRetryAfter(retryAfter time.Duration) *Error {
	clone := *e
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	clone.RetryAfter = retryAfter
	return &clone
}

// LogValue returns a stable, non-sensitive label for structured logs.
func LogValue(err error) string {
	if err == nil {
		return ""
	}
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr.Key
	}
	return fmt.Sprintf("%T", err)
}

var (
	ErrInvalidInput         = &Error{Code: 1001, Key: "AUTH_INVALID_INPUT", Message: "请求参数校验失败", HTTPStatus: 400}
	ErrInvalidCredentials   = &Error{Code: 1002, Key: "AUTH_INVALID_CREDENTIALS", Message: "用户名或密码错误", HTTPStatus: 401}
	ErrTokenInvalid         = &Error{Code: 1003, Key: "AUTH_TOKEN_INVALID", Message: "访问令牌无效", HTTPStatus: 401}
	ErrTokenExpired         = &Error{Code: 1004, Key: "AUTH_TOKEN_EXPIRED", Message: "访问令牌已过期", HTTPStatus: 401}
	ErrRefreshInvalid       = &Error{Code: 1005, Key: "AUTH_REFRESH_INVALID", Message: "刷新令牌无效或已过期", HTTPStatus: 401}
	ErrRefreshReused        = &Error{Code: 1006, Key: "AUTH_REFRESH_REUSED", Message: "刷新令牌已失效，请重新登录", HTTPStatus: 401}
	ErrAccountDisabled      = &Error{Code: 1007, Key: "AUTH_ACCOUNT_DISABLED", Message: "账号已被禁用", HTTPStatus: 403}
	ErrForbidden            = &Error{Code: 1008, Key: "AUTH_FORBIDDEN", Message: "无权访问该资源", HTTPStatus: 403}
	ErrAuthBodyLarge        = &Error{Code: 1016, Key: "AUTH_BODY_TOO_LARGE", Message: "登录或注册请求超过 8 KiB", HTTPStatus: 413}
	ErrRegistrationConflict = &Error{Code: 1017, Key: "AUTH_REGISTRATION_CONFLICT", Message: "无法使用这组注册信息，请核对用户名和邮箱或尝试登录", HTTPStatus: 409}
	ErrResourceLimit        = &Error{Code: 4008, Key: "SYSTEM_RATE_LIMITED", Message: "请求过于频繁，请稍后重试", HTTPStatus: 429}
	ErrLoginRateLimited     = &Error{Code: 1011, Key: "AUTH_LOGIN_RATE_LIMITED", Message: "登录尝试过于频繁，请稍后再试", HTTPStatus: 429}
	ErrRegisterRateLimited  = &Error{Code: 1012, Key: "AUTH_REGISTER_RATE_LIMITED", Message: "注册请求过于频繁，请稍后再试", HTTPStatus: 429}
	ErrTermsRequired        = &Error{Code: 1014, Key: "AUTH_TERMS_REQUIRED", Message: "请完成服务协议、隐私告知及成年确认", HTTPStatus: 400}
	ErrTermsChanged         = &Error{Code: 1015, Key: "AUTH_TERMS_CHANGED", Message: "条款已更新，请重新阅读并确认", HTTPStatus: 409}
	ErrOriginRejected       = &Error{Code: 1013, Key: "AUTH_ORIGIN_REJECTED", Message: "请求来源不被允许", HTTPStatus: 403}

	ErrProfileNotCompleted = &Error{Code: 2001, Key: "PROFILE_NOT_COMPLETED", Message: "请先完成健身档案", HTTPStatus: 409}
	ErrConditionNotFound   = &Error{Code: 2002, Key: "PROFILE_CONDITION_NOT_FOUND", Message: "伤病记录不存在", HTTPStatus: 404}
	ErrInjuryStatusInvalid = &Error{Code: 2011, Key: "INJURY_STATUS_INVALID", Message: "伤病声明与现有记录冲突", HTTPStatus: 409}

	ErrEquipmentNotFound          = &Error{Code: 2003, Key: "EQUIPMENT_NOT_FOUND", Message: "器械不存在", HTTPStatus: 404}
	ErrEquipmentCategoryNotFound  = &Error{Code: 2004, Key: "EQUIPMENT_CATEGORY_NOT_FOUND", Message: "器械分类不存在", HTTPStatus: 404}
	ErrEquipmentCategoryInUse     = &Error{Code: 2005, Key: "EQUIPMENT_CATEGORY_IN_USE", Message: "分类下仍有器械，不能删除", HTTPStatus: 409}
	ErrFileNotFound               = &Error{Code: 2006, Key: "FILE_NOT_FOUND", Message: "文件不存在或无权访问", HTTPStatus: 404}
	ErrFileTypeNotAllowed         = &Error{Code: 2007, Key: "FILE_TYPE_NOT_ALLOWED", Message: "仅支持 JPEG 或 PNG 图片", HTTPStatus: 400}
	ErrFileTooLarge               = &Error{Code: 2008, Key: "FILE_TOO_LARGE", Message: "文件超过大小限制", HTTPStatus: 413}
	ErrEquipmentCategoryNameTaken = &Error{Code: 2012, Key: "EQUIPMENT_CATEGORY_NAME_TAKEN", Message: "分类名称已存在", HTTPStatus: 409}

	ErrAdminTargetNotUser     = &Error{Code: 2009, Key: "ADMIN_TARGET_NOT_USER", Message: "目标账号不是普通用户", HTTPStatus: 409}
	ErrAdminCannotDisableSelf = &Error{Code: 2010, Key: "ADMIN_CANNOT_DISABLE_SELF", Message: "管理员不能禁用自己", HTTPStatus: 409}

	ErrChatSessionNotFound   = &Error{Code: 2013, Key: "CHAT_SESSION_NOT_FOUND", Message: "会话不存在", HTTPStatus: 404}
	ErrChatMessageConflict   = &Error{Code: 2014, Key: "CHAT_MESSAGE_CONFLICT", Message: "消息标识已被使用", HTTPStatus: 409}
	ErrChatGenerationLimit   = &Error{Code: 2015, Key: "CHAT_GENERATION_LIMIT", Message: "生成任务数已达上限", HTTPStatus: 429}
	ErrChatSessionArchived   = &Error{Code: 2016, Key: "CHAT_SESSION_ARCHIVED", Message: "会话已归档，不能发送消息", HTTPStatus: 409}
	ErrChatInvalidCursor     = &Error{Code: 2017, Key: "CHAT_INVALID_CURSOR", Message: "消息游标无效", HTTPStatus: 400}
	ErrChatMessageInProgress = &Error{Code: 2018, Key: "CHAT_MESSAGE_IN_PROGRESS", Message: "该消息正在生成中", HTTPStatus: 409}
	ErrChatRateLimited       = &Error{Code: 2045, Key: "CHAT_RATE_LIMITED", Message: "聊天请求过于频繁，请稍后再试", HTTPStatus: 429}

	ErrKnowledgeDocumentNotFound   = &Error{Code: 2019, Key: "KNOWLEDGE_DOCUMENT_NOT_FOUND", Message: "知识文档不存在", HTTPStatus: 404}
	ErrKnowledgeVersionNotFound    = &Error{Code: 2020, Key: "KNOWLEDGE_VERSION_NOT_FOUND", Message: "知识文档版本不存在", HTTPStatus: 404}
	ErrKnowledgeVersionNotReady    = &Error{Code: 2021, Key: "KNOWLEDGE_VERSION_NOT_READY", Message: "该版本尚未完成索引", HTTPStatus: 409}
	ErrKnowledgeTaskNotFound       = &Error{Code: 2022, Key: "KNOWLEDGE_TASK_NOT_FOUND", Message: "索引任务不存在", HTTPStatus: 404}
	ErrKnowledgeTaskNotFailed      = &Error{Code: 2023, Key: "KNOWLEDGE_TASK_NOT_FAILED", Message: "只有失败的索引任务可以重试", HTTPStatus: 409}
	ErrKnowledgeFileTypeNotAllowed = &Error{Code: 2024, Key: "KNOWLEDGE_FILE_TYPE_NOT_ALLOWED", Message: "仅支持 PDF、TXT 或 Markdown 文档", HTTPStatus: 400}
	ErrKnowledgeFileTooLarge       = &Error{Code: 2025, Key: "KNOWLEDGE_FILE_TOO_LARGE", Message: "知识文档超过大小限制", HTTPStatus: 413}
	ErrFilePresignLimit            = &Error{Code: 2026, Key: "FILE_PRESIGN_LIMIT", Message: "文件上传或签名请求过于频繁，请稍后重试", HTTPStatus: 429}
	ErrFileUploadInvalid           = &Error{Code: 2027, Key: "FILE_UPLOAD_INVALID", Message: "文件校验失败，请重新上传", HTTPStatus: 400}
	ErrFileNotConfirmed            = &Error{Code: 2028, Key: "FILE_NOT_CONFIRMED", Message: "文件尚未完成确认", HTTPStatus: 409}
	ErrTrainingPlanNotFound        = &Error{Code: 2029, Key: "TRAINING_PLAN_NOT_FOUND", Message: "训练计划不存在", HTTPStatus: 404}

	ErrJournalConflict          = &Error{Code: 2047, Key: "JOURNAL_CONFLICT", Message: "日页已变更，请保留本地内容并重新加载", HTTPStatus: 409}
	ErrFoodCheckinNotFound      = &Error{Code: 2030, Key: "FOOD_CHECKIN_NOT_FOUND", Message: "打卡记录不存在", HTTPStatus: 404}
	ErrFoodRecognitionExpired   = &Error{Code: 2031, Key: "FOOD_RECOGNITION_EXPIRED", Message: "识别结果已过期，请重新识别", HTTPStatus: 410}
	ErrFoodItemLayoutInvalid    = &Error{Code: 2032, Key: "FOOD_ITEM_LAYOUT_INVALID", Message: "贴纸排版参数不合法", HTTPStatus: 400}
	ErrFoodStickerNotFound      = &Error{Code: 2033, Key: "FOOD_STICKER_NOT_FOUND", Message: "贴纸不存在", HTTPStatus: 404}
	ErrFoodStickerNotFailed     = &Error{Code: 2034, Key: "FOOD_STICKER_NOT_FAILED", Message: "只有失败的贴纸可以重试", HTTPStatus: 409}
	ErrFoodImageRequired        = &Error{Code: 2035, Key: "FOOD_IMAGE_REQUIRED", Message: "请先上传并确认识别图片", HTTPStatus: 400}
	ErrFoodStickerQuotaExceeded = &Error{Code: 2036, Key: "FOOD_STICKER_QUOTA_EXCEEDED", Message: "今日贴纸生成次数已达上限", HTTPStatus: 429}
	ErrFileInUse                = &Error{Code: 2037, Key: "FILE_IN_USE", Message: "文件仍被业务记录引用，不能删除", HTTPStatus: 409}

	ErrPoseSessionNotFound     = &Error{Code: 2038, Key: "POSE_SESSION_NOT_FOUND", Message: "姿态会话不存在", HTTPStatus: 404}
	ErrPoseSessionNotActive    = &Error{Code: 2039, Key: "POSE_SESSION_NOT_ACTIVE", Message: "姿态会话已结束，不能继续上报", HTTPStatus: 409}
	ErrPoseEventSeqConflict    = &Error{Code: 2040, Key: "POSE_EVENT_SEQ_CONFLICT", Message: "同一序号的上报内容不一致", HTTPStatus: 409}
	ErrPoseEventInvalid        = &Error{Code: 2041, Key: "POSE_EVENT_INVALID", Message: "姿态事件参数不合法", HTTPStatus: 400}
	ErrPoseRuleConfigNotFound  = &Error{Code: 2042, Key: "POSE_RULE_CONFIG_NOT_FOUND", Message: "姿态规则配置不存在或未发布", HTTPStatus: 409}
	ErrPoseRuleConfigImmutable = &Error{Code: 2043, Key: "POSE_RULE_CONFIG_IMMUTABLE", Message: "只有草稿规则可以修改", HTTPStatus: 409}
	ErrPoseReportNotFound      = &Error{Code: 2044, Key: "POSE_REPORT_NOT_FOUND", Message: "姿态报告不存在", HTTPStatus: 404}
	ErrPoseEventRateLimited    = &Error{Code: 2046, Key: "POSE_EVENT_RATE_LIMITED", Message: "姿态数据上报过于频繁，请稍后再试", HTTPStatus: 429}

	ErrAICapabilityNotAvailable = &Error{Code: 3001, Key: "AI_CAPABILITY_NOT_AVAILABLE", Message: "此 AI 功能暂时停用，可查阅历史或手动记录", HTTPStatus: 409}
	ErrAIUpstreamTimeout        = &Error{Code: 3002, Key: "AI_UPSTREAM_TIMEOUT", Message: "模型响应超时", HTTPStatus: 504}
	ErrAIUpstreamError          = &Error{Code: 3003, Key: "AI_UPSTREAM_ERROR", Message: "模型服务暂时不可用", HTTPStatus: 502}
	ErrAIInvalidOutput          = &Error{Code: 3004, Key: "AI_INVALID_OUTPUT", Message: "内容未通过安全或格式检查，已停止展示。请核对输入或联系人工反馈", HTTPStatus: 502}
	ErrAIConfigMissing          = &Error{Code: 3005, Key: "AI_CONFIG_MISSING", Message: "AI 服务配置不完整", HTTPStatus: 503}
	ErrAIRoutingFailed          = &Error{Code: 3006, Key: "AI_ROUTING_FAILED", Message: "意图识别失败", HTTPStatus: 502}
	ErrAIEmbeddingFailed        = &Error{Code: 3007, Key: "AI_EMBEDDING_FAILED", Message: "Embedding 服务暂时不可用", HTTPStatus: 502}
	ErrAIRetrievalFailed        = &Error{Code: 3008, Key: "AI_RETRIEVAL_FAILED", Message: "知识检索暂时不可用", HTTPStatus: 502}
	ErrAIIndexFailed            = &Error{Code: 3009, Key: "AI_INDEX_FAILED", Message: "知识索引失败", HTTPStatus: 502}
	ErrAIVisionFailed           = &Error{Code: 3010, Key: "AI_VISION_FAILED", Message: "视觉识别暂时不可用", HTTPStatus: 502}
	ErrAIVisionNoFood           = &Error{Code: 3011, Key: "AI_VISION_NO_FOOD", Message: "图片中没有可识别的食物", HTTPStatus: 422}
	ErrAIStickerRenderFailed    = &Error{Code: 3012, Key: "AI_STICKER_RENDER_FAILED", Message: "贴纸生成失败", HTTPStatus: 502}
	ErrAIImageInvalid           = &Error{Code: 3013, Key: "AI_IMAGE_INVALID", Message: "图片解码或尺寸校验失败", HTTPStatus: 400}

	ErrInternal                = &Error{Code: 4001, Key: "SYSTEM_INTERNAL", Message: "系统内部错误", HTTPStatus: 500}
	ErrNotReady                = &Error{Code: 4002, Key: "SYSTEM_NOT_READY", Message: "服务尚未就绪", HTTPStatus: 503}
	ErrNotFound                = &Error{Code: 4003, Key: "SYSTEM_NOT_FOUND", Message: "请求的资源不存在", HTTPStatus: 404}
	ErrFileStorageUnavailable  = &Error{Code: 4004, Key: "FILE_STORAGE_UNAVAILABLE", Message: "文件存储服务暂时不可用", HTTPStatus: 503}
	ErrFoodStickerRenderFailed = &Error{Code: 4005, Key: "FOOD_STICKER_RENDER_FAILED", Message: "贴纸生成失败，已回退显示原图", HTTPStatus: 500}
	ErrShuttingDown            = &Error{Code: 4006, Key: "SYSTEM_SHUTTING_DOWN", Message: "服务正在关闭，请稍后重试", HTTPStatus: 503}
	ErrInternalRateLimited     = &Error{Code: 4007, Key: "INTERNAL_RATE_LIMITED", Message: "内部接口请求过于频繁", HTTPStatus: 429}
)
