"""Semantics enrichment: confidence, evidence links, language hints."""

from __future__ import annotations

from typing import Any


def enrich_semantics(
    chunks: list[dict[str, Any]],
    ontology_bundle: dict[str, Any],
) -> dict[str, Any]:
    """Attach semantic metadata used by the knowledge graph and UI."""
    entities = ontology_bundle.get("entities") or []
    edges = list(ontology_bundle.get("edges") or [])

    mention_index: dict[str, list[str]] = {}
    for e in edges:
        if e.get("type") == "MENTIONS":
            mention_index.setdefault(e.get("from", ""), []).append(e.get("to", ""))

    enriched_chunks = []
    for ch in chunks:
        mentions = ch.get("mentions") or mention_index.get(ch.get("id", ""), [])
        enriched_chunks.append(
            {
                **ch,
                "semantics": {
                    "mention_count": len(mentions),
                    "confidence": 0.72 if mentions else 0.45,
                    "kind": "evidence",
                    "language": ch.get("language") or "en",
                },
            }
        )

    return {
        "chunks": enriched_chunks,
        "entities": entities,
        "edges": edges,
        "ontology_version": ontology_bundle.get("ontology_version"),
        "stage": "semantics",
    }
