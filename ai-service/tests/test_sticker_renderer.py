from __future__ import annotations

import io
from pathlib import Path

from PIL import Image, ImageDraw

from app.config import Settings
from app.imaging.sticker import StickerRenderer


def make_settings() -> Settings:
    return Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-embedding-key",
        checkpointer_backend="memory",
    )


def sample_jpeg() -> bytes:
    image = Image.new("RGB", (320, 240), (245, 245, 245))
    draw = ImageDraw.Draw(image)
    draw.ellipse((80, 40, 240, 200), fill=(210, 70, 45))
    draw.rectangle((150, 20, 170, 220), fill=(40, 110, 60))
    buffer = io.BytesIO()
    image.save(buffer, format="JPEG")
    return buffer.getvalue()


def test_renderer_outputs_valid_png_for_both_styles() -> None:
    settings = make_settings()
    if not Path(settings.sticker_model_path).is_file():
        import pytest

        pytest.skip("u2netp.onnx is not available")
    renderer = StickerRenderer(settings)
    data = sample_jpeg()

    for style in ("cutout", "pixel"):
        result = renderer.render(data, style, renderer.version_for(style))
        image = Image.open(io.BytesIO(result.image_bytes))
        image.load()
        assert image.format == "PNG"
        assert image.mode == "RGBA"
        assert max(image.size) <= settings.sticker_long_edge
        assert len(result.image_bytes) <= settings.sticker_max_bytes
        assert len(result.sha256) == 64
        assert 0 <= result.subject_ratio <= 1
        assert isinstance(result.low_confidence, bool)


def test_renderer_rejects_unknown_version() -> None:
    settings = make_settings()
    if not Path(settings.sticker_model_path).is_file():
        import pytest

        pytest.skip("u2netp.onnx is not available")
    renderer = StickerRenderer(settings)
    try:
        renderer.render(sample_jpeg(), "pixel", "other-version")
    except Exception as exc:
        assert getattr(exc, "error_key", "") == "AI_IMAGE_INVALID"
    else:
        raise AssertionError("unknown style version must be rejected")