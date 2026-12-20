from __future__ import annotations

import io
import re
from dataclasses import dataclass
from pathlib import Path

from pypdf import PdfReader


@dataclass(frozen=True)
class Section:
    path: str
    text: str


@dataclass(frozen=True)
class ParsedDocument:
    title: str
    sections: list[Section]


def parse_document(data: bytes, filename: str, title: str) -> ParsedDocument:
    extension = Path(filename).suffix.lower()
    if extension == ".pdf" or data.startswith(b"%PDF-"):
        return _parse_pdf(data, title)
    try:
        text = data.decode("utf-8-sig")
    except UnicodeDecodeError as exc:
        raise ValueError("文档不是有效的 UTF-8 文本") from exc
    if extension in {".md", ".markdown"}:
        return _parse_markdown(text, title)
    cleaned = _clean_text(text)
    if not cleaned:
        raise ValueError("文档没有可索引的文本")
    return ParsedDocument(title=title, sections=[Section(path=title, text=cleaned)])


def _parse_pdf(data: bytes, title: str) -> ParsedDocument:
    try:
        reader = PdfReader(io.BytesIO(data))
    except Exception as exc:
        raise ValueError("PDF 解析失败") from exc
    pages = [_clean_text(page.extract_text() or "") for page in reader.pages]
    if not any(pages):
        raise ValueError("PDF 没有可提取的文本；扫描件需要 OCR，当前版本不支持")

    outline = []
    try:
        outline = _outline_entries(reader)
    except Exception:
        outline = []
    sections: list[Section] = []
    if outline:
        for page_index, path in _page_section_paths(outline, len(pages), title):
            text = pages[page_index] if page_index < len(pages) else ""
            if text:
                sections.append(Section(path=path[:1024], text=text))
    else:
        for index, text in enumerate(pages):
            if text:
                sections.append(Section(path=f"{title}/第 {index + 1} 页"[:1024], text=text))

    if not sections:
        raise ValueError("PDF 没有可索引的文本")
    return ParsedDocument(title=title, sections=_merge_same_path(sections))


def _outline_entries(reader: PdfReader) -> list[tuple[int, str, int]]:
    entries: list[tuple[int, str, int]] = []

    def walk(items: object, depth: int) -> None:
        if not isinstance(items, list):
            return
        for item in items:
            if isinstance(item, list):
                walk(item, depth + 1)
                continue
            try:
                page_index = reader.get_destination_page_number(item)
            except Exception:
                continue
            page_title = str(getattr(item, "title", "")).strip()
            if page_title:
                entries.append((page_index, page_title, depth))

    walk(reader.outline, 0)
    return entries


def _page_section_paths(
    entries: list[tuple[int, str, int]],
    page_count: int,
    title: str,
) -> list[tuple[int, str]]:
    ordered = sorted(entries, key=lambda item: (item[0], item[2]))
    active: dict[int, str] = {}
    result: list[tuple[int, str]] = []
    entry_index = 0
    for page_index in range(page_count):
        while entry_index < len(ordered) and ordered[entry_index][0] <= page_index:
            _, entry_title, depth = ordered[entry_index]
            active[depth] = entry_title
            for deeper in [key for key in active if key > depth]:
                active.pop(deeper, None)
            entry_index += 1
        path = " / ".join(active[key] for key in sorted(active))
        result.append((page_index, f"{title} / {path}" if path else title))
    return result


def _parse_markdown(text: str, title: str) -> ParsedDocument:
    heading_pattern = re.compile(r"^(#{1,6})\s+(.*\S)\s*$")
    stack: list[tuple[int, str]] = []
    sections: list[Section] = []
    current_path = title
    buffer: list[str] = []

    def flush() -> None:
        if not buffer:
            return
        cleaned = _clean_text("\n".join(buffer))
        if cleaned:
            sections.append(Section(path=current_path[:1024], text=cleaned))
        buffer.clear()

    for line in text.splitlines():
        match = heading_pattern.match(line)
        if match:
            flush()
            level = len(match.group(1))
            heading = match.group(2).strip()
            while stack and stack[-1][0] >= level:
                stack.pop()
            stack.append((level, heading))
            current_path = title + " / " + " / ".join(item[1] for item in stack)
        else:
            buffer.append(line)
    flush()

    if not sections:
        cleaned = _clean_text(text)
        if not cleaned:
            raise ValueError("文档没有可索引的文本")
        return ParsedDocument(title=title, sections=[Section(path=title, text=cleaned)])
    return ParsedDocument(title=title, sections=_merge_same_path(sections))


def _clean_text(text: str) -> str:
    normalized = text.replace("\r\n", "\n").replace("\r", "\n").replace("　", " ")
    lines: list[str] = []
    for raw in normalized.split("\n"):
        line = re.sub(r"[ \t]+", " ", raw).strip()
        if re.fullmatch(r"\d{1,4}", line):
            continue
        lines.append(line)
    cleaned = "\n".join(lines)
    cleaned = re.sub(r"\n{3,}", "\n\n", cleaned)
    return cleaned.strip()


def _merge_same_path(sections: list[Section]) -> list[Section]:
    merged: list[Section] = []
    for section in sections:
        if merged and merged[-1].path == section.path:
            merged[-1] = Section(path=section.path, text=merged[-1].text + "\n\n" + section.text)
        else:
            merged.append(section)
    return merged