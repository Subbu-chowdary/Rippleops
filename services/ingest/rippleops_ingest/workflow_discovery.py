"""P6: discover candidate workflows from observed ticket/event sequences.

Documented workflows stay separate from observed behaviour until reviewed.
Lifecycle: candidate → inferred → reviewed → validated → active → superseded
"""

from __future__ import annotations

import hashlib
from collections import defaultdict
from typing import Any


def _wf_id(name: str) -> str:
    return "wf-" + hashlib.sha1(name.encode()).hexdigest()[:10]


def discover_from_events(events: list[dict[str, Any]]) -> dict[str, Any]:
    """Mine ordered status transitions into a candidate Workflow + steps.

    Each event: {entity_id, status|step, ts, actor?}
    """
    by_entity: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for ev in events:
        eid = str(ev.get("entity_id") or "")
        if not eid:
            continue
        by_entity[eid].append(ev)

    transition_counts: dict[tuple[str, str], int] = defaultdict(int)
    for eid, seq in by_entity.items():
        seq = sorted(seq, key=lambda e: str(e.get("ts") or ""))
        for a, b in zip(seq, seq[1:]):
            sa = str(a.get("status") or a.get("step") or "").strip()
            sb = str(b.get("status") or b.get("step") or "").strip()
            if sa and sb and sa != sb:
                transition_counts[(sa, sb)] += 1

    if not transition_counts:
        return {"workflows": [], "status": "empty"}

    # Rank transitions; build one candidate workflow from top path.
    ranked = sorted(transition_counts.items(), key=lambda kv: (-kv[1], kv[0][0], kv[0][1]))
    steps: list[str] = []
    seen: set[str] = set()
    for (a, b), _ in ranked[:12]:
        if a not in seen:
            steps.append(a)
            seen.add(a)
        if b not in seen:
            steps.append(b)
            seen.add(b)

    name = "Observed process: " + " → ".join(steps[:5])
    wid = _wf_id(name)
    workflow = {
        "id": wid,
        "labels": ["Workflow"],
        "properties": {
            "name": name,
            "lifecycle": "candidate",
            "source": "observed",
            "ontology_primitive": "Workflow",
            "schema_version": "enterprise-v1",
            "evidence_entities": len(by_entity),
            "transition_samples": sum(transition_counts.values()),
        },
    }
    step_nodes = []
    edges = []
    for i, step in enumerate(steps):
        sid = f"{wid}-step-{i}"
        step_nodes.append(
            {
                "id": sid,
                "labels": ["WorkflowStep"],
                "properties": {
                    "name": step,
                    "order": i,
                    "workflow_id": wid,
                    "ontology_primitive": "Workflow",
                },
            }
        )
        edges.append(
            {
                "id": f"e-{wid}-has-{i}",
                "type": "HAS_STEP",
                "from": wid,
                "to": sid,
                "properties": {"order": i},
            }
        )
        if i > 0:
            edges.append(
                {
                    "id": f"e-{wid}-next-{i}",
                    "type": "NEXT",
                    "from": f"{wid}-step-{i-1}",
                    "to": sid,
                    "properties": {},
                }
            )

    return {
        "status": "ok",
        "lifecycle": "candidate",
        "workflows": [workflow],
        "steps": step_nodes,
        "edges": edges,
        "note": "Observed only — not executable until reviewed/validated",
    }
