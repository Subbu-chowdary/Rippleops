"""Claim extraction — propositions backed by chunk evidence (P3 / S10)."""

from __future__ import annotations

import hashlib
import re
import time
from typing import Any

_CLAIM_PATTERNS = [
    re.compile(r"(?P<sub>.+?)\s+(?:owns?|owned by)\s+(?P<obj>.+)", re.I),
    re.compile(r"(?P<sub>.+?)\s+(?:requires?|must|needs?)\s+(?P<obj>.+)", re.I),
    re.compile(r"(?P<sub>.+?)\s+(?:depends on|reli(?:es|ant) on)\s+(?P<obj>.+)", re.I),
    re.compile(r"(?P<sub>.+?)\s+(?:is responsible for)\s+(?P<obj>.+)", re.I),
]


def _claim_id(subject: str, predicate: str, obj: str, chunk_id: str) -> str:
    raw = f"{subject}|{predicate}|{obj}|{chunk_id}".lower().strip()
    return "claim-" + hashlib.sha1(raw.encode()).hexdigest()[:12]


def extract_claims(text: str, chunk_id: str, *, doc_id: str = "", doc_version: str = "") -> list[dict[str, Any]]:
    """Return Claim nodes + SUPPORTS edges from sentence heuristics."""
    claims: list[dict[str, Any]] = []
    edges: list[dict[str, Any]] = []
    observed_at = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    for sent in re.split(r"[.!?\n]+", text or ""):
        sent = sent.strip(" \t-:;")
        if len(sent) < 12 or len(sent) > 280:
            continue
        for pat in _CLAIM_PATTERNS:
            m = pat.search(sent)
            if not m:
                continue
            sub = m.group("sub").strip()[:120]
            obj = m.group("obj").strip()[:120]
            pred = "ASSERTS"
            if re.search(r"own", pat.pattern, re.I):
                pred = "OWNED_BY" if "owned by" in sent.lower() else "OWNS"
            elif re.search(r"require|must|need", pat.pattern, re.I):
                pred = "REQUIRES"
            elif re.search(r"depend|reli", pat.pattern, re.I):
                pred = "DEPENDS_ON"
            elif re.search(r"responsible", pat.pattern, re.I):
                pred = "RESPONSIBLE_FOR"
            cid = _claim_id(sub, pred, obj, chunk_id)
            claims.append(
                {
                    "id": cid,
                    "labels": ["Claim"],
                    "properties": {
                        "subject": sub,
                        "predicate": pred,
                        "object": obj,
                        "text": sent,
                        "verification_state": "source_asserted",
                        "confidence": 0.55,
                        "chunk_id": chunk_id,
                        "doc_id": doc_id,
                        "doc_version": doc_version,
                        "observed_at": observed_at,
                        "ontology_primitive": "Claim",
                        "schema_version": "enterprise-v1",
                    },
                }
            )
            edges.append(
                {
                    "id": f"e-{chunk_id}-supports-{cid}",
                    "type": "SUPPORTS",
                    "from": chunk_id,
                    "to": cid,
                    "properties": {"role": "evidence"},
                }
            )
            edges.append(
                {
                    "id": f"e-{cid}-about",
                    "type": "ABOUT",
                    "from": cid,
                    "to": doc_id or chunk_id,
                    "properties": {},
                }
            )
            break
    return [{"claim": c, "edges": [e for e in edges if e["to"] == c["id"] or e["from"] == c["id"]]} for c in claims]


def flatten_claim_batch(items: list[dict[str, Any]]) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    claims: list[dict[str, Any]] = []
    edges: list[dict[str, Any]] = []
    seen: set[str] = set()
    for item in items:
        c = item["claim"]
        if c["id"] in seen:
            continue
        seen.add(c["id"])
        claims.append(c)
        edges.extend(item.get("edges") or [])
    contra = detect_contradictions(claims)
    edges.extend(contra)
    for e in contra:
        for c in claims:
            if c["id"] in (e["from"], e["to"]):
                c["properties"]["verification_state"] = "conflict"
    return claims, edges


def detect_contradictions(claims: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Emit CONTRADICTS edges when same subject+predicate has disagreeing objects.

    Research (ContextOS / rrxiv): keep both claims dual-live; never merge.
    """
    by_key: dict[tuple[str, str], list[dict[str, Any]]] = {}
    for c in claims:
        props = c.get("properties") or {}
        sub = str(props.get("subject") or "").strip().lower()
        pred = str(props.get("predicate") or "").strip().upper()
        if not sub or not pred:
            continue
        by_key.setdefault((sub, pred), []).append(c)

    edges: list[dict[str, Any]] = []
    for (_sub, _pred), group in by_key.items():
        if len(group) < 2:
            continue
        objects = {str((g.get("properties") or {}).get("object") or "").strip().lower() for g in group}
        objects.discard("")
        if len(objects) < 2:
            continue
        # Pairwise CONTRADICTS (undirected as two directed edges for graph stores).
        for i, a in enumerate(group):
            for b in group[i + 1 :]:
                oa = str((a.get("properties") or {}).get("object") or "").strip().lower()
                ob = str((b.get("properties") or {}).get("object") or "").strip().lower()
                if oa == ob:
                    continue
                edges.append(
                    {
                        "id": f"e-contra-{a['id']}-{b['id']}",
                        "type": "CONTRADICTS",
                        "from": a["id"],
                        "to": b["id"],
                        "properties": {"status": "unresolved", "schema_version": "enterprise-v1"},
                    }
                )
                edges.append(
                    {
                        "id": f"e-contra-{b['id']}-{a['id']}",
                        "type": "CONTRADICTS",
                        "from": b["id"],
                        "to": a["id"],
                        "properties": {"status": "unresolved", "schema_version": "enterprise-v1"},
                    }
                )
    return edges


def list_contradiction_groups(claims: list[dict[str, Any]], edges: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """API-shaped conflict groups for operator UX."""
    by_id = {c["id"]: c for c in claims}
    pairs: list[tuple[str, str]] = []
    seen: set[tuple[str, str]] = set()
    for e in edges:
        if e.get("type") != "CONTRADICTS":
            continue
        a, b = e.get("from"), e.get("to")
        if not a or not b:
            continue
        key = tuple(sorted([a, b]))
        if key in seen:
            continue
        seen.add(key)
        pairs.append((a, b))
    groups = []
    for a, b in pairs:
        ca, cb = by_id.get(a), by_id.get(b)
        if not ca or not cb:
            continue
        pa, pb = ca.get("properties") or {}, cb.get("properties") or {}
        groups.append(
            {
                "conflict_id": f"conflict:{a}:{b}",
                "status": "unresolved",
                "subject": pa.get("subject"),
                "predicate": pa.get("predicate"),
                "claims": [ca, cb],
                "values": [pa.get("object"), pb.get("object")],
            }
        )
    return groups
