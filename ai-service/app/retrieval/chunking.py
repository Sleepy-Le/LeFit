from __future__ import annotations

import re
from dataclasses import dataclass

from app.retrieval.parser import Section

TARGET_CHARS = 800
OVERLAP_CHARS = 80
MAX_CHUNK_CHARS = 8192


@dataclass(frozen=True)
class Chunk:
    section_path: str
    chunk_index: int
    text: str


def chunk_sections(
    sections: list[Section],
    target_chars: int = TARGET_CHARS,
    overlap_chars: int = OVERLAP_CHARS,
    max_chars: int = MAX_CHUNK_CHARS,
) -> list[Chunk]:
    chunks: list[Chunk] = []
    index = 0
    for section in sections:
        for text in _split_section(section.text, target_chars, overlap_chars, max_chars):
            chunks.append(
                Chunk(
                    section_path=section.path[:1024],
                    chunk_index=index,
                    text=text,
                )
            )
            index += 1
    return chunks


def _split_section(text: str, target: int, overlap: int, max_chars: int) -> list[str]:
    blocks = _blocks(text, target)
    if not blocks:
        return []
    result: list[str] = []
    current: list[str] = []
    current_len = 0

    for block in blocks:
        if len(block) > max_chars:
            raise ValueError(f"单个表格/列表块超过 {max_chars} 字符，无法安全分块")
        added = len(block) + (2 if current else 0)
        if current and current_len + added > target:
            merged = "\n\n".join(current).strip()
            if merged:
                result.append(merged)
            tail = merged[-overlap:] if overlap > 0 else ""
            current = [tail] if tail else []
            current_len = len(tail)
        current.append(block)
        current_len += len(block) + (2 if len(current) > 1 else 0)

    merged = "\n\n".join(current).strip()
    if merged:
        result.append(merged)
    return [item for item in result if item]


def _blocks(text: str, target: int) -> list[str]:
    normalized = re.sub(r"\n{3,}", "\n\n", text.strip())
    paragraphs = re.split(r"\n\s*\n", normalized)
    blocks: list[str] = []
    for paragraph in paragraphs:
        block = paragraph.strip()
        if not block:
            continue
        if _structured(block) or len(block) <= target:
            blocks.append(block)
        else:
            blocks.extend(_split_prose(block, target))
    return [block for block in blocks if block]


def _split_prose(block: str, target: int) -> list[str]:
    sentences = re.split(r"(?<=[。！？!?；;])", block)
    pieces: list[str] = []
    current = ""
    for sentence in sentences:
        if not sentence:
            continue
        if current and len(current) + len(sentence) > target:
            pieces.append(current.strip())
            current = sentence
        else:
            current += sentence
    if current.strip():
        pieces.append(current.strip())
    return pieces


def _structured(block: str) -> bool:
    lines = [line.strip() for line in block.splitlines() if line.strip()]
    if not lines:
        return False
    structured = sum(
        1
        for line in lines
        if line.startswith(("|", "- ", "* ", "+ "))
        or re.match(r"^\d+[.)]\s", line) is not None
    )
    return structured * 2 >= len(lines)