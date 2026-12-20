"""Capture only synthetic requests received by an ephemeral loopback provider."""

import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread
from unittest.mock import Mock

from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.privacy import profile_fields, training_fields
from app.schemas.intent import IntentDecision


class Consent:
    active = True
    checks = 0
    revoke_at = None

    async def check_consent(self, token, needs):
        self.checks += 1
        if self.checks == self.revoke_at:
            self.active = False
        return self.active and token == "7.2" and bool(needs)

    async def memory_items(self, *args):
        if not self.active:
            return []
        return [
            dict(
                id=1,
                version=1,
                consent=2,
                source="feedback",
                source_id="1",
                date_from="2026-12-01",
                date_to="2026-12-01",
                content="SAFE_VECTOR",
            )
        ]

    async def aclose(self):
        pass


async def classify(messages):
    return IntentDecision(intent="general")


def test_provider_fence():
    seen = []
    consent = Consent()

    class Server(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def do_POST(self):
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            seen.append(body)
            assert not self.headers.get("X-Privacy")
            self.send_response(200)
            stream = body.get("stream")
            self.send_header("Content-Type", "text/event-stream" if stream else "application/json")
            self.end_headers()
            if self.path.endswith("/embeddings"):
                self.wfile.write(
                    json.dumps({"data": [{"index": 0, "embedding": [1] * 1024}]}).encode()
                )
                return
            content = '{"draft":"安全测试"}' if "response_format" in body else "OK"
            message = {"role": "assistant", "content": content}
            choice = {
                "index": 0,
                "finish_reason": "stop",
                "delta" if stream else "message": message,
            }
            data = json.dumps(
                dict(
                    id="fixture",
                    model="fixture",
                    created=1,
                    choices=[choice],
                    object="chat.completion.chunk" if stream else "chat.completion",
                )
            )
            if stream:
                data = "data: " + data + "\n\ndata: [DONE]\n\n"
            self.wfile.write(data.encode())

    server = ThreadingHTTPServer(("127.0.0.1", 0), Server)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        url = f"http://127.0.0.1:{server.server_port}/v1"
        settings = Settings(
            _env_file=None,
            internal_secret="x" * 32,
            model_api_key="dummy",
            model_base_url=url,
            text_model="fixture",
            embedding_api_key="dummy",
            embedding_base_url=url,
            vision_base_url=url,
            checkpointer_backend="memory",
        )
        app = create_app(
            settings, classifier=classify, go_client=consent, sticker_renderer=object()
        )
        store = Mock()
        app.state.memory_tool.store = store
        base = dict(user_id=7, session_id=9, request_id="fixture")
        chat = dict(
            **base,
            thread_id="PRIVATE_ID",
            question="你好",
            user_message_id="PRIVATE_ID",
            assistant_message_id="PRIVATE_ID",
            history=[dict(message_id="PRIVATE_ID", role="user", content="SAFE_HISTORY")],
            profile={"email": "PRIVATE_EMAIL"},
        )
        follow = chat | dict(
            question="SAFE_FOLLOW",
            resource=dict(kind="equipment", id=99, date="2026-12-01", summary="SAFE_FACT"),
        )
        calls = [
            ("chat/stream", chat),
            ("chat/stream", follow),
            ("chat/title", base | dict(question="SAFE_TITLE", private="PRIVATE_EMAIL")),
            ("chat/summary", base | dict(messages=[dict(role="user", content="SAFE_SUMMARY")])),
            ("journal/polish", dict(food_records=1, photos=1, note="SAFE_NOTE")),
            ("memories/sync", dict(user_id=7, id=1, consent=2, version=1, remove=False)),
        ]
        with TestClient(app) as client:
            client.headers["X-Internal-Key"] = "x" * 32

            def post(pair):
                return client.post("/internal/v1/" + pair[0], json=pair[1])

            assert post(calls[0]).status_code == 403
            client.headers["X-Privacy"] = "8.2"
            assert post(calls[1]).status_code == 403
            client.headers["X-Privacy"] = "7.2"
            for idx, pair in enumerate(calls):
                res = post(pair)
                assert res.status_code == 200, (idx, res.status_code)
                assert len(seen) == idx + 1
            capture = json.dumps(seen)
            assert "PRIVATE_" not in capture
            for key in ["HISTORY", "FOLLOW", "FACT", "TITLE", "SUMMARY", "NOTE", "VECTOR"]:
                assert "SAFE_" + key in capture
            assert set(json.loads(seen[4]["messages"][-1]["content"])) == {
                "note",
                "food_records",
                "photos",
            }
            store.write.assert_called_once()
            # Revoke between route admission and the HTTP transport hook.
            consent.revoke_at = consent.checks + 2
            assert post(calls[2]).status_code != 200
            assert not consent.active
            for pair in calls + [
                calls[-1],
                ("vision/recognize", dict(user_id=7)),
                ("pose/comment", dict(user_id=7)),
            ]:
                assert post(pair).status_code == 403
            assert len(seen) == 6
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


def test_profile_allowlist():
    assert profile_fields(
        {
            "email": "no",
            "description": "no",
            "active_conditions": ["no"],
            "goal": "safe",
            "birth_year": 1999,
            "weekly_training_days": {"nested": "no"},
        }
    ) == {"goal": "safe"}


def test_training_allowlist():
    summary = training_fields(
        {
            "user_id": 42,
            "actual_training": {"sessions": 2, "note": "secret"},
            "adopted_plans": {"latest": {"plan_id": 13}, "count": 3},
        }
    )
    assert summary == {"actual_training": {"sessions": 2}, "adopted_plans": {"count": 3}}
