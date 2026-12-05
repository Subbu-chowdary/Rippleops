"""Parse files into plain text + metadata. Pure Python, no models: text, Markdown, CSV, JSON, HTML, PDF, Word, Excel."""

from __future__ import annotations

import csv
import io
import json
from dataclasses import dataclass
from html.parser import HTMLParser
from pathlib import Path


@dataclass
class ParsedDoc:
    doc_id: str
    title: str
    text: str
    language: str
    source_path: str
    content_type: str


SUPPORTED = {".md", ".txt", ".csv", ".json", ".html", ".htm", ".pdf", ".docx", ".xlsx"}

# What connectors may hand us by MIME type, mapped to the suffix the parser understands.
MIME_SUFFIX = {
    "text/plain": ".txt",
    "text/markdown": ".md",
    "text/csv": ".csv",
    "text/html": ".html",
    "application/json": ".json",
    "application/pdf": ".pdf",
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document": ".docx",
    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": ".xlsx",
}

MAX_BYTES = 20 * 1024 * 1024  # a larger file is skipped, not half-read
MAX_SHEET_ROWS = 5000


class _TextOnly(HTMLParser):
    """Visible text of an HTML page: no tags, scripts or styles; block elements become line breaks."""

    _BLOCK = {"p", "div", "br", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6", "section", "article", "table"}

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.parts: list[str] = []
        self._skip = 0

    def handle_starttag(self, tag: str, attrs) -> None:  # noqa: ANN001
        if tag in {"script", "style", "noscript", "template"}:
            self._skip += 1
        elif tag in self._BLOCK:
            self.parts.append("\n")

    def handle_endtag(self, tag: str) -> None:
        if tag in {"script", "style", "noscript", "template"} and self._skip:
            self._skip -= 1
        elif tag in self._BLOCK:
            self.parts.append("\n")

    def handle_data(self, data: str) -> None:
        if not self._skip:
            self.parts.append(data)


def _tidy(text: str) -> str:
    lines = [" ".join(line.split()) for line in text.splitlines()]
    out: list[str] = []
    for line in lines:
        if line or (out and out[-1]):
            out.append(line)
    return "\n".join(out).strip()


def html_to_text(html: str) -> str:
    p = _TextOnly()
    p.feed(html)
    p.close()
    return _tidy("".join(p.parts))


def _pdf_text(data: bytes) -> str:
    from pypdf import PdfReader

    reader = PdfReader(io.BytesIO(data))
    pages = []
    for i, page in enumerate(reader.pages, start=1):
        t = (page.extract_text() or "").strip()
        if t:
            pages.append(f"[page {i}]\n{t}")
    return "\n\n".join(pages)


def _docx_text(data: bytes) -> str:
    from docx import Document

    doc = Document(io.BytesIO(data))
    parts: list[str] = []
    for para in doc.paragraphs:
        t = para.text.strip()
        if not t:
            continue
        style = (para.style.name or "").lower() if para.style is not None else ""
        # Keep headings as Markdown headings, so the chunker splits on them.
        if style.startswith("heading"):
            level = "".join(ch for ch in style if ch.isdigit()) or "1"
            parts.append("#" * min(int(level), 6) + " " + t)
        else:
            parts.append(t)
    for table in doc.tables:
        for row in table.rows:
            cells = [c.text.strip() for c in row.cells]
            if any(cells):
                parts.append(" | ".join(cells))
    return "\n\n".join(parts)


def _xlsx_text(data: bytes) -> str:
    from openpyxl import load_workbook

    wb = load_workbook(io.BytesIO(data), read_only=True, data_only=True)
    parts: list[str] = []
    for ws in wb.worksheets:
        rows = ws.iter_rows(values_only=True)
        header = next(rows, None)
        if header is None:
            continue
        names = [str(h).strip() if h is not None else f"col{i + 1}" for i, h in enumerate(header)]
        parts.append(f"## {ws.title}")
        for n, row in enumerate(rows):
            if n >= MAX_SHEET_ROWS:
                break
            cells = [f"{names[i] if i < len(names) else f'col{i + 1}'}={v}" for i, v in enumerate(row) if v not in (None, "")]
            if cells:
                parts.append(" | ".join(cells))
    wb.close()
    return "\n".join(parts)


def text_from_bytes(data: bytes, suffix: str) -> tuple[str, str]:
    """Plain text and content type for a file's bytes. Unknown or unreadable files give empty text, never an error."""
    suffix = suffix.lower()
    if len(data) > MAX_BYTES:
        return "", suffix.lstrip(".")
    try:
        if suffix in {".md", ".txt"}:
            return data.decode("utf-8", errors="ignore"), suffix.lstrip(".")
        if suffix in {".html", ".htm"}:
            return html_to_text(data.decode("utf-8", errors="ignore")), "html"
        if suffix == ".csv":
            rows = list(csv.DictReader(io.StringIO(data.decode("utf-8", errors="ignore"))))
            return "\n".join(" | ".join(f"{k}={v}" for k, v in row.items()) for row in rows), "csv"
        if suffix == ".json":
            return json.dumps(json.loads(data.decode("utf-8", errors="ignore")), indent=2), "json"
        if suffix == ".pdf":
            return _pdf_text(data), "pdf"
        if suffix == ".docx":
            return _docx_text(data), "docx"
        if suffix == ".xlsx":
            return _xlsx_text(data), "xlsx"
    except Exception:  # noqa: BLE001 - a damaged file is skipped, the run goes on
        return "", suffix.lstrip(".")
    return "", suffix.lstrip(".")


def parse_corpus(corpus_dir: Path) -> list[ParsedDoc]:
    docs: list[ParsedDoc] = []
    if not corpus_dir.exists():
        return docs
    for path in sorted(corpus_dir.rglob("*")):
        if not path.is_file() or path.name.startswith(".") or path.name == "README.md":
            continue
        if path.suffix.lower() not in SUPPORTED:
            continue
        parsed = parse_file(path)
        if parsed and parsed.text.strip():
            docs.append(parsed)
    return docs


def parse_file(path: Path) -> ParsedDoc | None:
    suffix = path.suffix.lower()
    if suffix not in SUPPORTED:
        return None
    try:
        if path.stat().st_size > MAX_BYTES:
            return None
        data = path.read_bytes()
    except OSError:
        return None
    text, content_type = text_from_bytes(data, suffix)
    doc_id = f"doc-{path.stem}"
    title = path.stem.replace("-", " ").replace("_", " ")
    return ParsedDoc(doc_id, title, text, "en", str(path), content_type)
