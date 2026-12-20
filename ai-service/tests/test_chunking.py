from __future__ import annotations

import pytest

from app.retrieval.chunking import chunk_sections
from app.retrieval.parser import Section, parse_document


def test_markdown_sections_keep_heading_paths() -> None:
    data = (
        "# 深蹲\n\n"
        "深蹲是下肢基础动作。\n\n"
        "## 常见错误\n\n"
        "膝盖内扣是常见错误。\n\n"
        "## 注意事项\n\n"
        "保持脚尖与膝盖方向一致。\n"
    ).encode()

    parsed = parse_document(data, "squat.md", "深蹲指南")
    chunks = chunk_sections(parsed.sections)

    assert parsed.sections[0].path == "深蹲指南 / 深蹲"
    assert any("深蹲指南 / 深蹲 / 常见错误" in chunk.section_path for chunk in chunks)
    assert any("深蹲指南 / 深蹲 / 注意事项" in chunk.section_path for chunk in chunks)
    assert [chunk.chunk_index for chunk in chunks] == list(range(len(chunks)))


def test_chunking_does_not_split_table_block() -> None:
    table = "| 动作 | 组数 |\n| --- | --- |\n" + "\n".join(
        f"| 动作{i} | {i} |" for i in range(80)
    )
    text = "训练安排如下。\n\n" + table + "\n\n结束。"
    chunks = chunk_sections([Section(path="计划", text=text)], target_chars=200)

    table_chunks = [chunk.text for chunk in chunks if "| 动作 | 组数 |" in chunk.text]
    assert len(table_chunks) == 1
    assert table in table_chunks[0]


def test_chunking_uses_overlap() -> None:
    text = "。".join(f"第{i}条训练要点" for i in range(300)) + "。"
    chunks = chunk_sections([Section(path="要点", text=text)], target_chars=200, overlap_chars=40)

    assert len(chunks) > 2
    assert all(chunk.text for chunk in chunks)
    assert any(chunks[i].text[-40:] in chunks[i + 1].text for i in range(len(chunks) - 1))


def test_text_parser_rejects_invalid_utf8() -> None:
    with pytest.raises(ValueError, match="UTF-8"):
        parse_document(b"\xff\xfe\x00", "note.txt", "note")


def test_parser_removes_page_number_lines() -> None:
    parsed = parse_document("训练要点\n\n12\n\n保持呼吸。".encode(), "note.txt", "note")

    assert "12" not in parsed.sections[0].text
    assert "保持呼吸" in parsed.sections[0].text