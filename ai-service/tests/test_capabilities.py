from __future__ import annotations

from app.agents.capabilities import (
    AVAILABLE_INTENTS,
    PROFESSIONAL_INTENTS,
    UNAVAILABLE_INTENTS,
    is_available,
)


def test_all_five_intents_are_available() -> None:
    assert UNAVAILABLE_INTENTS == frozenset()
    for intent in ("general", "training_plan", "nutrition", "exercise_guide", "risk_check"):
        assert is_available(intent) is True
    assert AVAILABLE_INTENTS == {
        "general",
        "training_plan",
        "nutrition",
        "exercise_guide",
        "risk_check",
    }


def test_professional_intents_include_nutrition() -> None:
    assert PROFESSIONAL_INTENTS == (
        "training_plan",
        "nutrition",
        "exercise_guide",
        "risk_check",
    )
