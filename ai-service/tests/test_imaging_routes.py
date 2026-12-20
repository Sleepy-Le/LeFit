from __future__ import annotations

import base64

from fastapi.testclient import TestClient

from app.config import Settings
from app.imaging.sticker import StickerResult
from app.main import create_app
from app.privacy import authorize
from app.schemas.intent import IntentDecision


class FakeClassifier:
    async def __call__(self, messages):
        return IntentDecision(intent="general")


class FakeGoClient:
    def __init__(self) -> None:
        self.requested: list[int] = []

    async def get_ai_context(self, user_id: int, request_id: str) -> None:
        return None

    async def get_image_file(self, file_id: int, request_id: str) -> bytes:
        self.requested.append(file_id)
        return b"fake-jpeg-bytes"

    async def aclose(self) -> None:
        pass


class FakeRenderer:
    def __init__(self, fail: bool = False) -> None:
        self.fail = fail
        self.calls = 0

    def render(self, data: bytes, style: str, version: str) -> StickerResult:
        self.calls += 1
        if self.fail:
            raise RuntimeError("render failed")
        payload = b"\x89PNG\r\n\x1a\nsticker"
        return StickerResult(
            image_bytes=payload,
            width=32,
            height=24,
            sha256="a" * 64,
            low_confidence=True,
            subject_ratio=0.4,
            style_version=version,
        )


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


def make_app(renderer: FakeRenderer) -> tuple[TestClient, FakeGoClient]:
    go_client = FakeGoClient()
    app = create_app(
        make_settings(),
        classifier=FakeClassifier(),
        go_client=go_client,
        sticker_renderer=renderer,
    )
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    return TestClient(app), go_client


def request_payload() -> dict:
    return {
        "request_id": "req-1",
        "user_id": 7,
        "source_file_id": 11,
        "sticker_style": "pixel",
        "style_version": "u2netp-pixel-v1",
        "target_long_edge": 512,
        "max_bytes": 204800,
    }


def test_sticker_route_returns_base64_and_reads_source_bytes() -> None:
    renderer = FakeRenderer()
    client, go_client = make_app(renderer)
    with client:
        response = client.post(
            "/internal/v1/imaging/sticker",
            json=request_payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()
    assert body["code"] == 0
    assert base64.b64decode(body["data"]["image_base64"]).startswith(b"\x89PNG")
    assert body["data"]["low_confidence"] is True
    assert body["data"]["style_version"] == "u2netp-pixel-v1"
    assert go_client.requested == [11]
    assert renderer.calls == 1


def test_sticker_route_maps_render_failure() -> None:
    client, _ = make_app(FakeRenderer(fail=True))
    with client:
        response = client.post(
            "/internal/v1/imaging/sticker",
            json=request_payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 502
    assert response.json()["error_key"] == "AI_STICKER_RENDER_FAILED"


def test_sticker_route_requires_internal_key() -> None:
    client, _ = make_app(FakeRenderer())
    with client:
        response = client.post("/internal/v1/imaging/sticker", json=request_payload())

    assert response.status_code == 403