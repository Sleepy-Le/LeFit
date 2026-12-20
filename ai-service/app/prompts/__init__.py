from __future__ import annotations

from functools import cache
from pathlib import Path


@cache
def load_prompt(name: str) -> str:
    path = Path(__file__).with_name(f"{name}.md")
    return path.read_text(encoding="utf-8").strip()