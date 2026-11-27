"""Parse corpus files into plain text + metadata."""

from __future__ import annotations

import csv
import json
from dataclasses import dataclass
from pathlib import Path


@dataclass
class ParsedDoc:
    doc_id: str
    title: str
    text: str
    language: str
    source_path: str
    content_type: str


SUPPORTED = {".md", ".txt", ".csv", ".json", ".html"}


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
    doc_id = f"doc-{path.stem}"
    title = path.stem.replace("-", " ").replace("_", " ")
    try:
        if suffix in {".md", ".txt", ".html"}:
            text = path.read_text(encoding="utf-8", errors="ignore")
            return ParsedDoc(doc_id, title, text, "en", str(path), suffix.lstrip("."))
        if suffix == ".csv":
            rows = list(csv.DictReader(path.open(encoding="utf-8", errors="ignore")))
            lines = [" | ".join(f"{k}={v}" for k, v in row.items()) for row in rows]
            return ParsedDoc(doc_id, title, "\n".join(lines), "en", str(path), "csv")
        if suffix == ".json":
            data = json.loads(path.read_text(encoding="utf-8", errors="ignore"))
            return ParsedDoc(doc_id, title, json.dumps(data, indent=2), "en", str(path), "json")
    except OSError:
        return None
    return None
