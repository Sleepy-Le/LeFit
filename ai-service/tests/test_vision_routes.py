from __future__ import annotations

import io

from fastapi.testclient import TestClient
from PIL import Image

from app.config import Settings
from app.main import create_app
from app.privacy import authorize
from app.schemas.intent import IntentDecision
from app.schemas.nutrition import NutritionItem, NutritionRecognition


class FakeClassifier:
    async def __call__(self, messages):
        return IntentDecision(intent="general")


def image_bytes() -> bytes:
    image = Image.new("RGB", (64, 48), (240, 240, 240))
    buffer = io.BytesIO()
    image.save(buffer, format="PNG")
    return buffer.getvalue()


class FakeGoClient:
    def __init__(self, data: bytes | None = None) -> None:
        self.data = data if data is not None else image_bytes()

    async def get_ai_context(self, user_id: int, request_id: str) -> None:
        return None

    async def get_image_file(self, file_id: int, request_id: str) -> bytes:
        return self.data

    async def aclose(self) -> None:
        pass


class FailingVision:
    async def recognize(self, data, mime_type, question, request_id):
        from app.errors import AI_VISION_FAILED

        raise AI_VISION_FAILED

    async def aclose(self) -> None:
        pass


class FakeVision:
    def __init__(self, result: NutritionRecognition) -> None:
        self.result = result
        self.last: tuple[bytes, str, str] | None = None

    async def recognize(
        self,
        data: bytes,
        mime_type: str,
        question: str,
        request_id: str,
    ) -> NutritionRecognition:
        self.last = (data, mime_type, question)
        return self.result

    async def aclose(self) -> None:
        pass


def make_app(
    result: NutritionRecognition,
    data: bytes | None = None,
) -> tuple[TestClient, FakeVision, FakeGoClient]:
    settings = Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-embedding-key",
        checkpointer_backend="memory",
    )
    go_client = FakeGoClient(data)
    vision = FakeVision(result)
    app = create_app(
        settings,
        classifier=FakeClassifier(),
        go_client=go_client,
        vision_client=vision,
    )
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    return TestClient(app), vision, go_client


def payload() -> dict:
    return {
        "request_id": "req-1",
        "user_id": 7,
        "file_id": 11,
        "mime_type": "image/png",
        "width": 64,
        "height": 48,
        "question": "这顿饭多少热量",
    }


def test_recognize_returns_food_items_and_totals() -> None:
    result = NutritionRecognition(
        items=[
            NutritionItem(
                item_key="0",
                name="米饭",
                category="food",
                portion_value=150,
                portion_unit="g",
                calories_min=170,
                calories_max=200,
                protein_g_min=3.5,
                protein_g_max=4.5,
                confidence=0.82,
                basis="按熟米饭估算",
            ),
            NutritionItem(
                item_key="1",
                name="水杯",
                category="non_food",
                confidence=0.7,
            ),
        ],
        assumptions=["未识别到烹饪用油"],
    )
    client, vision, _ = make_app(result)
    with client:
        response = client.post(
            "/internal/v1/vision/recognize",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()["data"]
    assert body["total_calories_min"] == 170
    assert body["total_calories_max"] == 200
    assert body["items"][1]["category"] == "non_food"
    assert body["items"][1]["calories_min"] is None
    assert body["model"] == "qwen3-vl-plus"
    assert vision.last is not None
    assert vision.last[1] == "image/jpeg"
    assert vision.last[2] == "这顿饭多少热量"


def test_recognize_allows_non_food_only() -> None:
    result = NutritionRecognition(
        items=[NutritionItem(item_key="0", name="水杯", category="non_food")],
    )
    client, _, _ = make_app(result)
    with client:
        response = client.post(
            "/internal/v1/vision/recognize",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 200
    body = response.json()["data"]
    assert body["total_calories_min"] == 0
    assert body["total_calories_max"] == 0


def test_recognize_empty_result_is_failure() -> None:
    client, _, _ = make_app(NutritionRecognition(items=[]))
    with client:
        response = client.post(
            "/internal/v1/vision/recognize",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 422
    assert response.json()["error_key"] == "AI_VISION_NO_FOOD"


def test_recognize_rejects_invalid_image_bytes() -> None:
    client, _, _ = make_app(NutritionRecognition(items=[]), data=b"not-an-image")
    with client:
        response = client.post(
            "/internal/v1/vision/recognize",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 400
    assert response.json()["error_key"] == "AI_IMAGE_INVALID"


def test_recognize_requires_internal_key() -> None:
    client, _, _ = make_app(NutritionRecognition(items=[]))
    with client:
        response = client.post("/internal/v1/vision/recognize", json=payload())

    assert response.status_code == 403


def test_vision_provider_failure_is_not_fake_success() -> None:
    settings = Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-embedding-key",
        checkpointer_backend="memory",
    )
    app = create_app(
        settings,
        classifier=FakeClassifier(),
        go_client=FakeGoClient(),
        vision_client=FailingVision(),
    )
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    with TestClient(app) as client:
        response = client.post(
            "/internal/v1/vision/recognize",
            json=payload(),
            headers={"X-Internal-Key": "x" * 32},
        )

    assert response.status_code == 502
    assert response.json()["error_key"] == "AI_VISION_FAILED"
    assert response.json()["data"] is None


def test_same_image_clarification_and_unknown_macros() -> None:
    import pytest
    from pydantic import ValidationError

    first = NutritionRecognition(needs_clarification=True, clarification_question="是什么食物？")
    client, vision, _ = make_app(first)
    headers = {"X-Internal-Key": "x" * 32}
    url = "/internal/v1/vision/recognize"
    with client:
        assert client.post(url, json=payload(), headers=headers).json()["data"][
            "needs_clarification"
        ]
        food = dict(
            name="米饭",
            category="food",
            portion_value=100,
            portion_unit="g",
            calories_min=120,
            calories_max=140,
        )
        vision.result = NutritionRecognition(
            items=[
                NutritionItem(**food, protein_g_min=2, protein_g_max=3),
                NutritionItem(**food),
            ]
        )
        data = client.post(url, json={**payload(), "question": "两份米饭"}, headers=headers).json()[
            "data"
        ]
        assert vision.last and vision.last[2] == "两份米饭"
        assert data["protein_g_min"] is None and data["total_calories_max"] == 280
        with pytest.raises(ValidationError):
            NutritionItem(**food, protein_g_min=3)
        with pytest.raises(ValidationError):
            NutritionRecognition(items=[NutritionItem(**food, item_key="a")] * 2)
