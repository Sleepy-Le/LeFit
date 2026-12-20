from __future__ import annotations

from dataclasses import dataclass
from typing import Any


@dataclass(slots=True)
class AppError(Exception):
    code: int
    error_key: str
    message: str
    http_status: int = 400
    data: Any = None

    def __str__(self) -> str:
        return f"{self.error_key}: {self.message}"


AUTH_INVALID_INPUT = AppError(1001, "AUTH_INVALID_INPUT", "请求参数校验失败", 400)
AUTH_FORBIDDEN = AppError(1008, "AUTH_FORBIDDEN", "无权访问该资源", 403)

AI_CAPABILITY_NOT_AVAILABLE = AppError(
    3001, "AI_CAPABILITY_NOT_AVAILABLE", "该能力暂未开放", 409
)
AI_UPSTREAM_TIMEOUT = AppError(3002, "AI_UPSTREAM_TIMEOUT", "模型响应超时", 504)
AI_UPSTREAM_ERROR = AppError(3003, "AI_UPSTREAM_ERROR", "模型服务暂时不可用", 502)
AI_INVALID_OUTPUT = AppError(3004, "AI_INVALID_OUTPUT", "模型输出格式不正确", 502)
AI_CONFIG_MISSING = AppError(3005, "AI_CONFIG_MISSING", "AI 服务配置不完整", 503)
AI_ROUTING_FAILED = AppError(3006, "AI_ROUTING_FAILED", "意图识别失败", 502)
AI_EMBEDDING_FAILED = AppError(3007, "AI_EMBEDDING_FAILED", "Embedding 服务暂时不可用", 502)
AI_RETRIEVAL_FAILED = AppError(3008, "AI_RETRIEVAL_FAILED", "知识检索暂时不可用", 502)
AI_INDEX_FAILED = AppError(3009, "AI_INDEX_FAILED", "知识索引失败", 502)
AI_VISION_FAILED = AppError(3010, "AI_VISION_FAILED", "视觉模型暂时不可用", 502)
AI_VISION_NO_FOOD = AppError(3011, "AI_VISION_NO_FOOD", "图片中没有可识别的食物", 422)
AI_STICKER_RENDER_FAILED = AppError(
    3012, "AI_STICKER_RENDER_FAILED", "贴纸生成失败", 502
)
AI_IMAGE_INVALID = AppError(3013, "AI_IMAGE_INVALID", "图片解码或尺寸校验失败", 400)

SYSTEM_INTERNAL = AppError(4001, "SYSTEM_INTERNAL", "系统内部错误", 500)
SYSTEM_NOT_READY = AppError(4002, "SYSTEM_NOT_READY", "服务尚未就绪", 503)