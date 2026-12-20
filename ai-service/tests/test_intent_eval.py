from __future__ import annotations

import os
from pathlib import Path

import pytest
import yaml
from langchain_openai import ChatOpenAI

from app.agents.router import StructuredIntentClassifier, build_intent_messages
from app.config import Settings

CASES_FILE = Path(__file__).parent / "evals" / "intent_cases.yaml"


@pytest.mark.skipif(
    os.getenv("RUN_REAL_AI_TESTS") != "1",
    reason="requires RUN_REAL_AI_TESTS=1 and a real model key",
)
@pytest.mark.asyncio
async def test_intent_eval_set_with_real_model() -> None:
    settings = Settings(internal_secret="x" * 32)
    classifier = StructuredIntentClassifier(
        ChatOpenAI(
            model=settings.text_model,
            api_key=settings.model_api_key,
            base_url=settings.model_base_url,
            temperature=0,
        )
    )
    cases = yaml.safe_load(CASES_FILE.read_text(encoding="utf-8"))["cases"]

    for case in cases:
        decision = await classifier(
            build_intent_messages(case["question"], None, [], None)
        )
        assert decision.intent == case["expected"], case
        if case.get("needs_clarification"):
            assert decision.needs_clarification is True, case