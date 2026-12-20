from types import SimpleNamespace
from unittest.mock import AsyncMock, Mock

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.privacy import authorize


def test_private_caption():
    settings = Settings(
        _env_file=None,
        internal_secret="x" * 32,
        model_api_key="test-key",
        model_base_url="http://127.0.0.1:9/v1",
        text_model="test-model",
        embedding_api_key="test-key",
        checkpointer_backend="memory",
    )
    app = create_app(settings)
    app.dependency_overrides[authorize] = lambda: None  # Isolate this route. See test_privacy.py.
    create = AsyncMock()
    llm = Mock()
    options = llm.model.root_async_client.with_options
    options.return_value.chat.completions.create = create
    app.state.llm = llm
    client = TestClient(app)
    path = "/internal/v1/journal/polish"
    facts = {"food_records": 2, "photos": 1, "note": ""}
    assert client.post(path, json=facts).status_code == 403
    client.headers["X-Internal-Key"] = settings.internal_secret
    for extra in ({"image": "private"}, {"body": "secret"}, {"photos": 0, "food_records": 0}):
        assert client.post(path, json=facts | extra).status_code == 400
    create.assert_not_called()
    for text, valid in [
        ('{"draft":"记下了2条饮食记录。"}', True),
        ("{}", False),
        ('{"draft":"诊断"}', False),
        ('{"draft":"今天跑了9公里"}', False),
    ]:
        create.return_value = SimpleNamespace(
            choices=[SimpleNamespace(message=SimpleNamespace(content=text))]
        )
        res = client.post(path, json=facts)
        assert (res.status_code == 200) == valid
    options.assert_called_with(max_retries=0)
    create.side_effect = TimeoutError()
    assert client.post(path, json=facts).json()["error_key"] == "AI_UPSTREAM_TIMEOUT"
