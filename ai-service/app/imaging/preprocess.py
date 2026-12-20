from __future__ import annotations

import io
from dataclasses import dataclass

from PIL import Image, ImageOps

from app.errors import AI_IMAGE_INVALID

_MAX_PIXELS = 25_000_000
_VISION_MAX_EDGE = 1568


@dataclass(slots=True)
class PreparedImage:
    data: bytes
    mime_type: str
    width: int
    height: int


def prepare_for_vision(data: bytes) -> PreparedImage:
    try:
        image = Image.open(io.BytesIO(data))
        image = ImageOps.exif_transpose(image)
        image.load()
    except Exception as exc:
        raise AI_IMAGE_INVALID from exc
    if image.width <= 0 or image.height <= 0:
        raise AI_IMAGE_INVALID
    if image.width * image.height > _MAX_PIXELS:
        raise AI_IMAGE_INVALID
    if image.mode in {"RGBA", "LA"} or (image.mode == "P" and "transparency" in image.info):
        rgba = image.convert("RGBA")
        background = Image.new("RGB", rgba.size, (255, 255, 255))
        background.paste(rgba, mask=rgba.getchannel("A"))
        image = background
    else:
        image = image.convert("RGB")
    if max(image.size) > _VISION_MAX_EDGE:
        image = image.copy()
        image.thumbnail((_VISION_MAX_EDGE, _VISION_MAX_EDGE), Image.Resampling.LANCZOS)
    buffer = io.BytesIO()
    image.save(buffer, format="JPEG", quality=88, optimize=True)
    return PreparedImage(
        data=buffer.getvalue(),
        mime_type="image/jpeg",
        width=image.width,
        height=image.height,
    )