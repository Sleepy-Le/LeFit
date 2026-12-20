from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field


class StickerRequest(BaseModel):
    request_id: str = Field(min_length=1, max_length=64)
    user_id: int = Field(gt=0)
    source_file_id: int = Field(gt=0)
    sticker_style: Literal["pixel", "cutout"]
    style_version: str = Field(min_length=1, max_length=32)
    target_long_edge: int = Field(default=512, ge=64, le=1024)
    max_bytes: int = Field(default=204800, ge=1024)