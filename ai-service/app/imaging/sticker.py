from __future__ import annotations

import gc
import hashlib
import io
import threading
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageFilter, ImageOps

from app.config import Settings
from app.errors import AI_CONFIG_MISSING, AI_IMAGE_INVALID, AI_STICKER_RENDER_FAILED

_MEAN = np.array([0.485, 0.456, 0.406], dtype=np.float32)
_STD = np.array([0.229, 0.224, 0.225], dtype=np.float32)


@dataclass(slots=True)
class StickerResult:
    image_bytes: bytes
    width: int
    height: int
    sha256: str
    low_confidence: bool
    subject_ratio: float
    style_version: str


class StickerRenderer:
    def __init__(self, settings: Settings) -> None:
        path = Path(settings.sticker_model_path)
        if not path.is_absolute():
            path = Path(__file__).resolve().parents[2] / path
        if not path.is_file():
            raise AI_CONFIG_MISSING
        self._model_path = path
        self._input_size = settings.sticker_input_size
        self._threshold = settings.sticker_confidence_threshold
        self._low_subject_ratio = settings.sticker_low_subject_ratio
        self._high_subject_ratio = settings.sticker_high_subject_ratio
        self._idle_release_seconds = settings.sticker_idle_release_seconds
        self._long_edge = settings.sticker_long_edge
        self._max_bytes = settings.sticker_max_bytes
        self._palette_colors = settings.sticker_palette_colors
        self._outline_px = settings.sticker_outline_px
        self._style_versions = {
            "pixel": settings.sticker_style_version_pixel,
            "cutout": settings.sticker_style_version_cutout,
        }
        self._session: Any = None
        self._input_name = ""
        self._lock = threading.Lock()
        self._last_used = time.monotonic()

    @property
    def style_versions(self) -> dict[str, str]:
        return dict(self._style_versions)

    def validate(self) -> None:
        """启动自检：确认权重可加载后立即释放，不常驻占用内存。"""
        self._ensure_session()
        with self._lock:
            self._session = None
            self._input_name = ""

    def version_for(self, style: str) -> str:
        version = self._style_versions.get(style)
        if version is None:
            raise AI_IMAGE_INVALID
        return version

    def render(self, data: bytes, style: str, requested_version: str) -> StickerResult:
        expected_version = self.version_for(style)
        if requested_version != expected_version:
            raise AI_IMAGE_INVALID
        image = _decode_image(data)
        if style == "pixel":
            image = _pixelate(image, self._palette_colors)
        session, input_name = self._ensure_session()
        alpha, mean_probability = _segment(
            session,
            input_name,
            image,
            self._input_size,
            self._threshold,
        )
        result = _compose(
            image,
            alpha,
            mean_probability,
            self._threshold,
            self._low_subject_ratio,
            self._high_subject_ratio,
            self._long_edge,
            self._max_bytes,
            self._outline_px,
        )
        self._last_used = time.monotonic()
        return StickerResult(
            image_bytes=result[0],
            width=result[1],
            height=result[2],
            sha256=hashlib.sha256(result[0]).hexdigest(),
            low_confidence=result[3],
            subject_ratio=result[4],
            style_version=expected_version,
        )

    def release_if_idle(self, now: float | None = None) -> bool:
        now = time.monotonic() if now is None else now
        with self._lock:
            if self._session is None:
                return False
            if now - self._last_used < self._idle_release_seconds:
                return False
            self._session = None
            self._input_name = ""
            gc.collect()
            return True

    def _ensure_session(self) -> tuple[Any, str]:
        with self._lock:
            if self._session is not None:
                return self._session, self._input_name
            try:
                import onnxruntime as ort

                options = ort.SessionOptions()
                options.intra_op_num_threads = 1
                options.inter_op_num_threads = 1
                session = ort.InferenceSession(
                    str(self._model_path),
                    sess_options=options,
                    providers=["CPUExecutionProvider"],
                )
            except Exception as exc:
                raise AI_CONFIG_MISSING from exc
            inputs = session.get_inputs()
            if not inputs:
                raise AI_CONFIG_MISSING
            self._session = session
            self._input_name = inputs[0].name
            return session, self._input_name


def _decode_image(data: bytes) -> Image.Image:
    try:
        image = Image.open(io.BytesIO(data))
        image = ImageOps.exif_transpose(image)
        image.load()
        image = image.convert("RGB")
    except Exception as exc:
        raise AI_IMAGE_INVALID from exc
    if image.width < 2 or image.height < 2:
        raise AI_IMAGE_INVALID
    return image


def _pixelate(image: Image.Image, colors: int) -> Image.Image:
    long_edge = max(image.width, image.height)
    target = max(32, long_edge // 8)
    scale = target / long_edge
    small_size = (
        max(1, int(round(image.width * scale))),
        max(1, int(round(image.height * scale))),
    )
    small = image.resize(small_size, Image.Resampling.BILINEAR)
    quantized = small.quantize(
        colors=colors,
        method=Image.Quantize.MEDIANCUT,
        dither=Image.Dither.NONE,
    ).convert("RGB")
    return quantized.resize(image.size, Image.Resampling.NEAREST)


def _segment(
    session: Any,
    input_name: str,
    image: Image.Image,
    input_size: int,
    threshold: float,
) -> tuple[np.ndarray, float]:
    resized = image.resize((input_size, input_size), Image.Resampling.BILINEAR)
    array = np.asarray(resized, dtype=np.float32) / 255.0
    array = (array - _MEAN) / _STD
    tensor = np.transpose(array, (2, 0, 1))[None, ...].astype(np.float32)
    try:
        outputs = session.run(None, {input_name: tensor})
    except Exception as exc:
        raise AI_STICKER_RENDER_FAILED from exc
    if not outputs:
        raise AI_STICKER_RENDER_FAILED
    prediction = np.asarray(outputs[0], dtype=np.float32).squeeze()
    if prediction.ndim != 2:
        raise AI_STICKER_RENDER_FAILED
    minimum = float(prediction.min())
    maximum = float(prediction.max())
    if maximum - minimum < 1e-6:
        normalized = np.zeros_like(prediction)
    else:
        normalized = (prediction - minimum) / (maximum - minimum)
    foreground = normalized[normalized >= threshold]
    mean_probability = float(foreground.mean()) if foreground.size else 0.0
    mask = Image.fromarray((normalized * 255.0).astype(np.uint8), mode="L")
    mask = mask.resize(image.size, Image.Resampling.LANCZOS)
    alpha = np.asarray(mask, dtype=np.uint8)
    return alpha, mean_probability


def _compose(
    image: Image.Image,
    alpha: np.ndarray,
    mean_probability: float,
    threshold: float,
    low_subject_ratio: float,
    high_subject_ratio: float,
    long_edge: int,
    max_bytes: int,
    outline_px: int,
) -> tuple[bytes, int, int, bool, float]:
    binary = np.where(alpha >= int(threshold * 255), 255, 0).astype(np.uint8)
    alpha_image = Image.fromarray(binary, mode="L")
    if alpha_image.getbbox() is None:
        return _empty_sticker(long_edge), long_edge, long_edge, True, 0.0

    dilated = alpha_image.filter(ImageFilter.MaxFilter(outline_px * 2 + 1))
    subject = image.convert("RGBA")
    subject.putalpha(alpha_image)
    outline = Image.new("RGBA", image.size, (255, 255, 255, 0))
    outline.putalpha(dilated)
    composed = Image.alpha_composite(outline, subject)

    bbox = dilated.getbbox()
    if bbox is None:
        return _empty_sticker(long_edge), long_edge, long_edge, True, 0.0
    padding = outline_px + 1
    bbox = (
        max(0, bbox[0] - padding),
        max(0, bbox[1] - padding),
        min(image.width, bbox[2] + padding),
        min(image.height, bbox[3] + padding),
    )
    composed = composed.crop(bbox)
    composed = _fit_long_edge(composed, long_edge)

    cropped_alpha = np.asarray(composed.getchannel("A"), dtype=np.uint8)
    subject_ratio = float((cropped_alpha > 0).sum()) / float(cropped_alpha.size)
    low_confidence = (
        subject_ratio < low_subject_ratio
        or subject_ratio > high_subject_ratio
        or mean_probability < threshold
    )

    encoded = _encode(composed, max_bytes)
    if encoded is None and max(composed.size) > 256:
        composed = _fit_long_edge(composed, 256)
        encoded = _encode(composed, max_bytes)
    if encoded is None:
        raise AI_STICKER_RENDER_FAILED
    return encoded, composed.width, composed.height, low_confidence, subject_ratio


def _fit_long_edge(image: Image.Image, long_edge: int) -> Image.Image:
    current = max(image.width, image.height)
    if current <= long_edge:
        return image
    scale = long_edge / current
    size = (max(1, int(round(image.width * scale))), max(1, int(round(image.height * scale))))
    return image.resize(size, Image.Resampling.LANCZOS)


def _encode(image: Image.Image, max_bytes: int) -> bytes | None:
    buffer = io.BytesIO()
    image.save(buffer, format="PNG", optimize=True)
    data = buffer.getvalue()
    return data if len(data) <= max_bytes else None


def _empty_sticker(long_edge: int) -> bytes:
    image = Image.new("RGBA", (long_edge, long_edge), (0, 0, 0, 0))
    return _encode(image, 10 * 1024 * 1024) or b""