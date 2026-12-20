from __future__ import annotations

import asyncio
import os
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
from knowledge_eval import run_evaluation  # noqa: E402

pytestmark = pytest.mark.skipif(
    os.getenv("RUN_KNOWLEDGE_EVAL") != "1",
    reason="set RUN_KNOWLEDGE_EVAL=1 to run the real retrieval evaluation",
)


def test_knowledge_eval_baseline() -> None:
    report = asyncio.run(run_evaluation("eval_test"))
    metrics = report["metrics"]
    assert metrics["recall_at_5"] >= 0.8
    assert metrics["mrr"] >= 0.7
    assert metrics["no_result_accuracy"] >= 0.75
    parameters = report["parameters"]
    assert parameters["embedding_model"]
    assert parameters["embedding_dimension"] == 1024
    assert parameters["table"] == "kb_chunks_eval_test"