"""Relevance gate: only promote plant-useful chunks into the per-org graph (T2).

T0 raw / T1 staged stay on disk; Relate gets filtered chunks + entities.
"""

from __future__ import annotations

import os
import re
from typing import Any

_SIGNAL = re.compile(
    r"\b("
    r"machine|line|compressor|pump|motor|valve|seal|bearing|sensor|"
    r"pressure|temperature|vibration|alarm|fault|failure|leak|spare|"
    r"work[\s-]?order|maintenance|pm|oem|sop|procedure|inventory|part|"
    r"sku|assy|assembly|downtime|operator|technician"
    r")\b",
    re.I,
)


def min_chars() -> int:
    return max(40, int(os.getenv("RIPPLEOPS_RELEVANCE_MIN_CHARS", "80")))


def max_chunks_per_doc() -> int:
    return max(1, int(os.getenv("RIPPLEOPS_RELEVANCE_MAX_CHUNKS", "40")))


def chunk_is_relevant(text: str, mentions: list[str] | None = None) -> bool:
    t = (text or "").strip()
    if not t:
        return False
    # Linked chunks (entities / connector tags) may be short tickets — keep a low floor.
    if mentions:
        return len(t) >= 24
    if len(t) < min_chars():
        return False
    # RIPPLEOPS_RELEVANCE_GATE=off keeps every chunk of reasonable length, for sources that are not about plant
    # equipment (policies, HR, general notes): the keyword gate would otherwise drop them.
    if os.getenv("RIPPLEOPS_RELEVANCE_GATE", "on").strip().lower() in {"off", "0", "false", "no"}:
        return True
    return bool(_SIGNAL.search(t))


def filter_batch(
    chunks: list[dict[str, Any]],
    entities: list[dict[str, Any]] | None = None,
    edges: list[dict[str, Any]] | None = None,
) -> tuple[list[dict[str, Any]], list[dict[str, Any]], list[dict[str, Any]], dict[str, Any]]:
    """Drop low-signal chunks; keep edges/entities that touch survivors."""
    kept: list[dict[str, Any]] = []
    for ch in chunks or []:
        mentions = ch.get("mentions") if isinstance(ch.get("mentions"), list) else None
        if chunk_is_relevant(str(ch.get("text") or ""), mentions):
            kept.append(ch)
        if len(kept) >= max_chunks_per_doc():
            break

    keep_ids = {str(c.get("id")) for c in kept}
    doc_ids = {str(c.get("doc_id")) for c in kept if c.get("doc_id")}
    live = keep_ids | doc_ids

    filtered_edges: list[dict[str, Any]] = []
    for e in edges or []:
        frm, to = str(e.get("from") or ""), str(e.get("to") or "")
        if frm in live or to in live:
            filtered_edges.append(e)
            live.add(frm)
            live.add(to)

    filtered_ents = [e for e in (entities or []) if str(e.get("id")) in live]

    stats = {
        "tier": "T2",
        "chunks_in": len(chunks or []),
        "chunks_out": len(kept),
        "entities_out": len(filtered_ents),
        "edges_out": len(filtered_edges),
        "dropped": len(chunks or []) - len(kept),
    }
    return kept, filtered_ents, filtered_edges, stats
