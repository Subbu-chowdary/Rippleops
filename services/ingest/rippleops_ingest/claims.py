"""Claim extraction — propositions backed by chunk evidence (P3 / S10)."""

from __future__ import annotations

import hashlib
import re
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
    return claims, edges
