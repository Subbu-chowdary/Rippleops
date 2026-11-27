"""Chunk documents into citable units."""

from __future__ import annotations

import hashlib
import re
from dataclasses import dataclass

from rippleops_ingest.parse import ParsedDoc


@dataclass
class Chunk:
    id: str
    doc_id: str
    text: str
    language: str
    page: int
    mentions: list[str]


def chunk_document(doc: ParsedDoc, max_chars: int = 800, overlap: int = 100) -> list[Chunk]:
    # Prefer markdown headings as split points
    sections = re.split(r"\n(?=#{1,3}\s)", doc.text)
    pieces: list[str] = []
    for section in sections:
        section = section.strip()
        if not section:
            continue
        if len(section) <= max_chars:
            pieces.append(section)
            continue
        start = 0
        while start < len(section):
            end = min(len(section), start + max_chars)
            pieces.append(section[start:end].strip())
            if end >= len(section):
                break
            start = max(end - overlap, start + 1)

    chunks: list[Chunk] = []
    for i, text in enumerate(pieces, start=1):
        if not text:
            continue
        digest = hashlib.sha1(f"{doc.doc_id}:{i}:{text[:64]}".encode()).hexdigest()[:10]
        chunks.append(
            Chunk(
                id=f"chunk-{doc.doc_id}-{i}-{digest}",
                doc_id=doc.doc_id,
                text=text,
                language=doc.language,
                page=i,
                mentions=[],
            )
        )
    return chunks
