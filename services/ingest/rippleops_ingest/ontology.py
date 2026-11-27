"""Ontology mapping: extracted entities → universal + domain labels."""

from __future__ import annotations

from typing import Any


# Universal core (ADR-004) → plant demo instance labels.
ONTOLOGY = {
    "Machine": {"primitive": "Entity", "domain": "plant"},
    "Part": {"primitive": "Entity", "domain": "plant"},
    "Ticket": {"primitive": "Event", "domain": "plant"},
    "Fault": {"primitive": "Claim", "domain": "plant"},
    "Bin": {"primitive": "Entity", "domain": "plant"},
    "Document": {"primitive": "Source", "domain": "universal"},
    "Chunk": {"primitive": "Evidence", "domain": "universal"},
}


def map_ontology(entities: list[dict[str, Any]], edges: list[dict[str, Any]]) -> dict[str, Any]:
    """Annotate entities with ontology primitives for graph semantics."""
    mapped = []
    for ent in entities:
        labels = list(ent.get("labels") or [])
        primary = labels[0] if labels else "Entity"
        meta = ONTOLOGY.get(primary, {"primitive": "Entity", "domain": "unknown"})
        props = dict(ent.get("properties") or {})
        props["ontology_primitive"] = meta["primitive"]
        props["ontology_domain"] = meta["domain"]
        mapped.append({**ent, "labels": labels, "properties": props})
    return {
        "entities": mapped,
        "edges": edges,
        "ontology_version": "plant-v1",
        "primitives": sorted({ONTOLOGY[k]["primitive"] for k in ONTOLOGY}),
    }
