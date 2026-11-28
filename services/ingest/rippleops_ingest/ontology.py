"""Ontology mapping: extracted entities → universal + domain labels."""

from __future__ import annotations

from typing import Any

# Universal enterprise core (ADR-010) + retained plant demo labels.
ONTOLOGY = {
    "Machine": {"primitive": "Entity", "domain": "plant"},
    "Part": {"primitive": "Entity", "domain": "plant"},
    "Ticket": {"primitive": "Event", "domain": "plant"},
    "Fault": {"primitive": "Claim", "domain": "plant"},
    "Bin": {"primitive": "Entity", "domain": "plant"},
    "Document": {"primitive": "Source", "domain": "universal"},
    "DocumentVersion": {"primitive": "Source", "domain": "universal"},
    "Chunk": {"primitive": "Evidence", "domain": "universal"},
    "Claim": {"primitive": "Claim", "domain": "universal"},
    "Entity": {"primitive": "Entity", "domain": "universal"},
    "Person": {"primitive": "Entity", "domain": "universal"},
    "Service": {"primitive": "Entity", "domain": "universal"},
    "System": {"primitive": "Entity", "domain": "universal"},
    "Workflow": {"primitive": "Workflow", "domain": "universal"},
    "Event": {"primitive": "Event", "domain": "universal"},
    "Connector": {"primitive": "Source", "domain": "universal"},
}

ONTOLOGY_VERSION = "enterprise-v1"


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
        props.setdefault("schema_version", ONTOLOGY_VERSION)
        mapped.append({**ent, "labels": labels, "properties": props})
    return {
        "entities": mapped,
        "edges": edges,
        "ontology_version": ONTOLOGY_VERSION,
        "primitives": sorted({v["primitive"] for v in ONTOLOGY.values()}),
    }
