from functools import lru_cache
from pathlib import Path
from typing import Literal

from pydantic import AliasChoices, Field
from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_prefix="LEFIT_AI_",
        env_file=Path(__file__).resolve().parents[2] / ".env",
        env_file_encoding="utf-8",
        extra="ignore",
        populate_by_name=True,
    )

    app_name: str = "lefit-ai-service"
    host: str = "127.0.0.1"
    port: int = 8090
    log_level: str = "INFO"

    internal_secret: str = Field(min_length=32)

    pg_dsn: str = Field(
        default="postgresql://lefit:lefit@127.0.0.1:5432/lefit",
        validation_alias=AliasChoices("LEFIT_PG_DSN", "PG_DSN"),
    )
    pg_pool_max: int = Field(
        default=10,
        ge=1,
        le=50,
        validation_alias=AliasChoices("LEFIT_AI_PG_POOL_MAX", "PG_POOL_MAX"),
    )
    kb_table_version: str = Field(
        default="v1",
        min_length=1,
        max_length=32,
        validation_alias=AliasChoices("LEFIT_AI_KB_TABLE_VERSION", "KB_TABLE_VERSION"),
    )

    model_api_key: str = Field(
        min_length=1,
        validation_alias=AliasChoices("DEEPSEEK_API_KEY", "LEFIT_AI_MODEL_API_KEY"),
    )
    model_base_url: str = Field(
        default="https://api.deepseek.com/v1",
        validation_alias=AliasChoices("LEFIT_AI_MODEL_BASE_URL", "DEEPSEEK_BASE_URL"),
    )
    text_model: str = Field(
        default="deepseek-chat",
        validation_alias=AliasChoices("LEFIT_AI_TEXT_MODEL", "DEEPSEEK_MODEL"),
    )
    model_timeout_seconds: float = Field(default=60.0, gt=0)
    model_max_retries: int = Field(default=0, ge=0, le=3)
    model_temperature: float = Field(default=0.4, ge=0, le=2)

    vision_api_key: str = ""
    vision_base_url: str = "https://dashscope.aliyuncs.com/compatible-mode/v1"
    vision_model: str = "qwen3-vl-plus"
    vision_timeout_seconds: float = Field(default=60.0, gt=0)
    vision_max_retries: int = Field(default=0, ge=0, le=3)

    sticker_model_path: str = "models/u2netp.onnx"
    sticker_input_size: int = Field(default=320, ge=64, le=1024)
    sticker_confidence_threshold: float = Field(default=0.5, ge=0, le=1)
    sticker_low_subject_ratio: float = Field(default=0.02, ge=0, le=1)
    sticker_high_subject_ratio: float = Field(default=0.98, ge=0, le=1)
    sticker_idle_release_seconds: int = Field(default=600, ge=1)
    sticker_long_edge: int = Field(default=512, ge=64, le=1024)
    sticker_max_bytes: int = Field(default=204800, ge=1024)
    sticker_palette_colors: int = Field(default=32, ge=2, le=256)
    sticker_outline_px: int = Field(default=2, ge=1, le=4)
    sticker_style_version_pixel: str = "u2netp-pixel-v1"
    sticker_style_version_cutout: str = "u2netp-cutout-v1"

    embedding_base_url: str = "https://dashscope.aliyuncs.com/compatible-mode/v1"
    embedding_model: str = "qwen3.7-text-embedding"
    embedding_api_key: str = ""
    embedding_dimension: int = Field(default=1024, ge=1, le=8192)
    embedding_batch_size: int = Field(default=16, ge=1)
    embedding_timeout_seconds: float = Field(default=30.0, gt=0)

    retrieval_min_similarity: float = Field(
        default=0.35,
        ge=0,
        le=1,
        validation_alias=AliasChoices(
            "LEFIT_AI_RETRIEVAL_MIN_SIMILARITY",
            "RETRIEVAL_MIN_SIMILARITY",
        ),
    )
    retrieval_dense_limit: int = Field(default=20, ge=1, le=100)
    retrieval_fulltext_limit: int = Field(default=20, ge=1, le=100)
    retrieval_rrf_k: int = Field(default=60, ge=1, le=1000)
    retrieval_top_k: int = Field(default=5, ge=1, le=50)
    retrieval_cache_ttl_seconds: int = Field(default=1800, ge=0, le=86400)
    embedding_cache_ttl_seconds: int = Field(default=604800, ge=0)
    knowledge_index_timeout_seconds: float = Field(default=300.0, gt=0)

    redis_url: str = Field(
        default="redis://127.0.0.1:6379/0",
        validation_alias=AliasChoices("LEFIT_AI_REDIS_URL", "REDIS_URL"),
    )
    redis_cache_url: str = Field(
        default="redis://127.0.0.1:6379/2",
        min_length=1,
        validation_alias=AliasChoices("LEFIT_AI_REDIS_CACHE_URL", "REDIS_CACHE_URL"),
    )
    checkpointer_backend: Literal["redis", "memory"] = "redis"
    go_internal_base_url: str = "http://127.0.0.1:8081"
    go_internal_timeout_seconds: float = Field(default=5.0, gt=0)

    @property
    def model_provider(self) -> Literal["openai-compatible"]:
        return "openai-compatible"


@lru_cache(maxsize=1)
def get_settings() -> Settings:
    return Settings()