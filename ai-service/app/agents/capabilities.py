from __future__ import annotations

import os

PROFESSIONAL_INTENTS = ("training_plan", "nutrition", "exercise_guide", "risk_check")

AVAILABLE_INTENTS = frozenset({"general", *PROFESSIONAL_INTENTS})
UNAVAILABLE_INTENTS: frozenset[str] = frozenset()


def is_available(intent: str) -> bool:
    disabled = {x.strip() for x in os.getenv("LEFIT_AI_DISABLED", "").split(",")}
    return intent in AVAILABLE_INTENTS and intent not in disabled and "chat" not in disabled
