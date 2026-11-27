"""Lightweight entity extraction for plant-maintenance demo corpus."""

from __future__ import annotations

import re
from dataclasses import dataclass, field


@dataclass
class Extraction:
    entities: list[dict] = field(default_factory=list)
    edges: list[dict] = field(default_factory=list)
    mentions: list[str] = field(default_factory=list)


MACHINE_RE = re.compile(r"\b(LINE\d+-COMP|[A-Z]{2,}\d+-COMP)\b", re.I)
PART_RE = re.compile(r"\b(SEAL-[A-Z0-9-]+|PART-[A-Z0-9-]+)\b", re.I)
TICKET_RE = re.compile(r"\b(MT-\d+|WO-\d+|TK-\d+)\b", re.I)
FAULT_RE = re.compile(r"\b(pressure\s+drop|overheat|vibration|leak)\b", re.I)
BIN_RE = re.compile(r"\bbin\s+([A-Z]?\-?\d+)\b", re.I)


def extract_from_text(text: str, chunk_id: str) -> Extraction:
    ex = Extraction()
    seen: set[str] = set()

    def add_entity(eid: str, labels: list[str], props: dict) -> None:
        if eid in seen:
            return
        seen.add(eid)
        ex.entities.append({"id": eid, "labels": labels, "properties": props})
        ex.mentions.append(eid)
        ex.edges.append(
            {
                "id": f"e-{chunk_id}-m-{eid}",
                "type": "MENTIONS",
                "from": chunk_id,
                "to": eid,
                "properties": {},
            }
        )

    for m in MACHINE_RE.findall(text):
        code = m.upper()
        add_entity(f"machine-{code.lower()}", ["Machine"], {"code": code, "name": code})

    for m in PART_RE.findall(text):
        code = m.upper()
        add_entity(f"part-{code.lower()}", ["Part"], {"code": code, "name": code})

    for m in TICKET_RE.findall(text):
        tid = m.upper()
        add_entity(f"ticket-{tid}", ["Ticket"], {"id": tid, "summary": tid})

    for m in FAULT_RE.findall(text):
        name = m.lower()
        eid = f"fault-{name.replace(' ', '-')}"
        add_entity(eid, ["Fault"], {"name": name, "code": name.upper().replace(" ", "-")})

    for m in BIN_RE.findall(text):
        code = m.upper() if m.startswith("B") else f"B-{m}"
        add_entity(f"bin-{code.lower()}", ["Bin"], {"code": code})

    return ex
