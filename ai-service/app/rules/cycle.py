"""Export the rule vocabulary for offline scheduling, independent of model availability."""

import json
from pathlib import Path

from app.rules.engine import load_default_rules

OUTPUT = Path(__file__).resolve().parents[3] / "backend-go/internal/workout/contra.json"


def export_rules() -> str:
    rules = load_default_rules()
    data = {
        "version": rules.version,
        "rules": [
            {"id": r.id, "parts": r.body_parts, "movements": r.movements}
            for r in rules.rules
        ],
    }
    return json.dumps(data, ensure_ascii=False, indent=2) + "\n"


if __name__ == "__main__":
    OUTPUT.write_text(export_rules(), encoding="utf-8")
