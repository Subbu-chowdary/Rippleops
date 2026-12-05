"""Entity and relationship extraction with rules only: no language model, no network, deterministic.

Entities come from code patterns (parts, machines, tickets, bins), phrases (lines, faults) and the people a sentence
names in a role ("handled by Ravi", "planner: Priya"), plus e-mail addresses and @handles from chat sources.

Relationships are typed and come only from text that says how two things relate. A ticket's entry runs from its number
to the next ticket number (a log entry spans several sentences), and within it the ticket is REPORTED_ON a machine,
OF_TYPE a fault, HANDLED_BY a person and USES_PART a part it replaced or needed. Outside ticket entries, one sentence
at a time: a part STOCKED_IN a bin (with the quantity when stated), a machine ON_LINE a line or OWNED_BY a person. Things that merely appear together are not
linked: that turns the graph into a hairball and every path runs through it. Documents already link to what they
mention through their chunks.

A resolver, when given, maps a code to the id the graph already uses (so "SEAL-DV-22" in a new ticket joins the part
that is already there instead of creating a second one). Extra part and machine code prefixes come from
RIPPLEOPS_EXTRACT_PART_PREFIXES and RIPPLEOPS_EXTRACT_MACHINE_PREFIXES (comma separated).
"""

from __future__ import annotations

import os
import re
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any

Resolver = Callable[[str, str], "str | None"]

_PART_PREFIXES = ["SEAL", "BRG", "BELT", "ORING", "FILTER", "NOZZLE", "PART", "GASKET", "VALVE", "SKU", "FLT", "SPR"]
_MACHINE_PREFIXES = ["PUMP", "BOILER", "COMP", "CONV", "CHILLER", "MOTOR", "FAN", "PRESS", "MIXER", "AHU"]

_FAULTS = [
    "pressure drop", "low pressure", "high pressure", "oil leak", "seal leak", "air leak", "leak", "leaking",
    "overheating", "overheat", "high temperature", "vibration", "bearing noise", "noise", "belt slip", "slipping",
    "low steam", "low cooling", "trip", "tripping", "blockage", "clogged", "corrosion", "misalignment", "wear",
]
_FAULT_CANON = {"leaking": "leak", "overheat": "overheating", "slipping": "belt slip", "tripping": "trip", "clogged": "blockage"}

_ROLE = r"(?i:handled by|assigned to|resolved by|fixed by|done by|owner(?:\s+is)?:?|owned by|planner:?|technician:?|engineer:?|operator:?|reported by)"
_NAME = r"([A-Z][a-z]{2,}(?:\s[A-Z][a-z]{2,})?)"
_PERSON_RE = re.compile(_ROLE + r"\s+" + _NAME)
_EMAIL_RE = re.compile(r"\b([a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,})\b", re.I)
_HANDLE_RE = re.compile(r"(?<![\w@])@([a-z][a-z0-9._-]{2,30})\b", re.I)
_TICKET_RE = re.compile(r"\b((?:MT|WO|TK|INC|CR)-\d{2,})\b", re.I)
_LINE_RE = re.compile(r"\bline\s*[-#]?\s*(\d{1,3})\b", re.I)
_BIN_RE = re.compile(r"\b(?:bin|rack|shelf)\s*[:#]?\s*([A-Z]{1,2}-?\d{1,3})\b", re.I)
_QTY_RE = re.compile(r"\b(?:quantity|qty|stock(?:\s+is)?)\s*[:=]?\s*(\d{1,5})\b|\b(\d{1,5})\s+(?:in stock|in stores|units|pcs|nos)\b", re.I)
_USE_RE = re.compile(r"\b(replac\w*|fit\w*|install\w*|used|uses|use|swap\w*|needs?|requires?|changed?)\b", re.I)
_ON_LINE_RE = re.compile(r"\b(?:on|at|in)\s+line\b", re.I)
_OWNER_RE = re.compile(r"\b(?:owner|owned by|responsible)\b", re.I)
_SENTENCE_RE = re.compile(r"(?<=[.!?\n])\s+")


@dataclass
class Extraction:
    entities: list[dict] = field(default_factory=list)
    edges: list[dict] = field(default_factory=list)
    mentions: list[str] = field(default_factory=list)


def _prefixes(env: str, base: list[str], org_extra: list[str] | None = None) -> list[str]:
    extra = [p.strip().upper() for p in os.getenv(env, "").split(",") if p.strip()]
    return sorted(set(base + extra + [p.upper() for p in (org_extra or [])]), key=len, reverse=True)


def _code_re(prefixes: list[str]) -> re.Pattern[str]:
    alt = "|".join(re.escape(p) for p in prefixes)
    # PREFIX-REST (SEAL-DV-22, BRG-6205) or PREFIX+digits (PUMP7, PUMP-7), and LINE3-COMP style machine codes.
    return re.compile(r"\b((?:" + alt + r")(?:-[A-Z0-9]+)+|(?:" + alt + r")\s?-?\d{1,4}[A-Z]?)\b", re.I)


def _slug(s: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", s.lower()).strip("-")


def _segments(text: str) -> list[str]:
    """Ticket entries (a ticket number up to the next one) and, outside them, single sentences."""
    out: list[str] = []
    # A ticket number repeated inside its own entry ("MT-1 ... see MT-1") does not start a new one.
    entries: list[int] = []
    seen: set[str] = set()
    for m in _TICKET_RE.finditer(text):
        code = m.group(1).upper()
        if code not in seen:
            seen.add(code)
            entries.append(m.start())
    head = text[: entries[0]] if entries else text
    out.extend(x.strip() for x in _SENTENCE_RE.split(head) if x.strip())
    for i, start in enumerate(entries):
        end = entries[i + 1] if i + 1 < len(entries) else len(text)
        out.append(text[start:end].strip())
    return out


def extract_rules(text: str, chunk_id: str, resolver: Resolver | None = None, semantics: Any = None) -> Extraction:
    """``semantics`` is the organisation's own (extra code prefixes and custom entity types); see semantics_config."""
    part_re = _code_re(_prefixes("RIPPLEOPS_EXTRACT_PART_PREFIXES", _PART_PREFIXES, getattr(semantics, "part_prefixes", None)))
    machine_re = _code_re(_prefixes("RIPPLEOPS_EXTRACT_MACHINE_PREFIXES", _MACHINE_PREFIXES, getattr(semantics, "machine_prefixes", None)))
    machine_line_re = re.compile(r"\b(LINE\d+-[A-Z]+)\b", re.I)
    ex = Extraction()
    known: dict[str, dict] = {}

    def entity(kind: str, code: str, default_id: str, props: dict) -> str:
        eid = (resolver(kind, code) if resolver else None) or default_id
        if eid not in known:
            known[eid] = {"id": eid, "labels": [kind], "properties": {**props, "extracted_by": "rules"}}
            ex.entities.append(known[eid])
            ex.mentions.append(eid)
            ex.edges.append({"id": f"e-{chunk_id}-m-{eid}", "type": "MENTIONS", "from": chunk_id, "to": eid, "properties": {}})
        return eid

    def link(frm: str, typ: str, to: str, props: dict | None = None) -> None:
        if frm == to:
            return
        eid = f"e-{frm}-{typ.lower()}-{to}"
        if any(e["id"] == eid for e in ex.edges):
            return
        ex.edges.append({"id": eid, "type": typ, "from": frm, "to": to, "properties": {**(props or {}), "extracted_by": "rules"}})

    for s in _segments(text):
        lower = s.lower()
        tickets = [entity("Ticket", t.upper(), t.upper(), {"code": t.upper(), "summary": s[:200]}) for t in dict.fromkeys(m.upper() for m in _TICKET_RE.findall(s))]
        machines: list[str] = []
        for code in dict.fromkeys(m.upper().replace(" ", "") for m in machine_line_re.findall(s) + machine_re.findall(s)):
            machines.append(entity("Machine", code, f"machine-{_slug(code)}", {"code": code, "name": code}))
        part_codes = [m.upper() for m in part_re.findall(s)]
        parts = [entity("Part", c, f"part-{_slug(c)}", {"code": c, "name": c}) for c in dict.fromkeys(part_codes) if c not in {m.upper() for m in machine_re.findall(s)}]
        lines = [entity("Line", f"LINE-{n}", f"line-{int(n)}", {"code": f"LINE-{int(n)}", "name": f"Line {int(n)}"}) for n in dict.fromkeys(_LINE_RE.findall(s))]
        bins = []
        for b in dict.fromkeys(m.upper() for m in _BIN_RE.findall(s)):
            code = b if "-" in b else f"{b[0]}-{b[1:]}"
            bins.append(entity("Bin", code, f"bin-{_slug(code).replace('-', '')}", {"code": code}))
        for ce in getattr(semantics, "entities", None) or []:
            for code in dict.fromkeys(m.group(0) for m in ce.regex().finditer(s)):
                entity(ce.kind, code, f"{ce.id_prefix}-{_slug(code)}", {"code": code, "name": code})
        faults = []
        for f in _FAULTS:
            if re.search(r"\b" + re.escape(f) + r"\b", lower):
                name = _FAULT_CANON.get(f, f)
                if any(name != g and name in g for g in faults):
                    continue
                faults.append(name)
        fault_ids = [entity("Fault", n.upper().replace(" ", "-"), f"fault-{_slug(n)}", {"name": n, "code": n.upper().replace(" ", "-")}) for n in dict.fromkeys(faults)]
        people = [entity("Person", n, f"person-{_slug(n)}", {"name": n}) for n in dict.fromkeys(_PERSON_RE.findall(s))]
        for e in dict.fromkeys(m.lower() for m in _EMAIL_RE.findall(s)):
            entity("Person", e, f"person-{_slug(e)}", {"name": e.split("@")[0], "email": e})
        for h in dict.fromkeys(m.lower() for m in _HANDLE_RE.findall(s)):
            if not _EMAIL_RE.search("@" + h):
                entity("Person", "@" + h, f"person-{_slug(h)}", {"name": h, "handle": "@" + h})

        # Typed relationships, only where this sentence says how the things relate.
        for t in tickets:
            for m in machines:
                link(t, "REPORTED_ON", m)
            for f in fault_ids:
                link(t, "OF_TYPE", f)
            for p in people:
                link(t, "HANDLED_BY", p)
            if _USE_RE.search(s):
                for p in parts:
                    link(t, "USES_PART", p)
        if bins and parts:
            q = _QTY_RE.search(s)
            qty = int(q.group(1) or q.group(2)) if q else None
            for p in parts:
                for b in bins:
                    link(p, "STOCKED_IN", b, {"qty": qty} if qty is not None else None)
        if lines and machines and (_ON_LINE_RE.search(s) or not tickets):
            for m in machines:
                link(m, "ON_LINE", lines[0])
        if machines and people and _OWNER_RE.search(s) and not tickets:
            for m in machines:
                link(m, "OWNED_BY", people[0])
    return ex


def builtin_reference() -> dict[str, Any]:
    """What the extractor knows without any organisation settings: shown in the console so people can see the rules."""
    return {
        "entity_kinds": [
            {"kind": "Machine", "how": "A code starting with a machine prefix (PUMP-7, BOILER-2) or LINE3-COMP", "prefixes": sorted(_MACHINE_PREFIXES)},
            {"kind": "Part", "how": "A code starting with a part prefix (SEAL-DV-22, BRG-6205)", "prefixes": sorted(_PART_PREFIXES)},
            {"kind": "Ticket", "how": "MT-, WO-, TK-, INC- or CR- followed by digits", "prefixes": ["MT", "WO", "TK", "INC", "CR"]},
            {"kind": "Bin", "how": "The word bin, rack or shelf followed by a code (bin B-14)", "prefixes": []},
            {"kind": "Line", "how": "The word line followed by a number (Line 3)", "prefixes": []},
            {"kind": "Fault", "how": "A known fault phrase (pressure drop, oil leak, overheating)", "prefixes": []},
            {"kind": "Person", "how": "A name after a role (handled by Ravi, planner: Priya), an e-mail address or an @handle", "prefixes": []},
        ],
        "relationships": [
            {"type": "REPORTED_ON", "from": "Ticket", "to": "Machine", "when": "in the same ticket entry"},
            {"type": "OF_TYPE", "from": "Ticket", "to": "Fault", "when": "in the same ticket entry"},
            {"type": "HANDLED_BY", "from": "Ticket", "to": "Person", "when": "in the same ticket entry"},
            {"type": "USES_PART", "from": "Ticket", "to": "Part", "when": "the entry says replaced, fitted, used or needed"},
            {"type": "STOCKED_IN", "from": "Part", "to": "Bin", "when": "in one sentence (the quantity is kept when stated)"},
            {"type": "ON_LINE", "from": "Machine", "to": "Line", "when": "in one sentence"},
            {"type": "OWNED_BY", "from": "Machine", "to": "Person", "when": "a sentence with owner or responsible"},
        ],
        "never_linked": "Things that only appear together are not linked: that would make every path run through noise.",
    }
