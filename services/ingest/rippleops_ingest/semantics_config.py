"""Per-organisation semantics: what this organisation's codes and entity types look like.

The rules extractor knows parts, machines, tickets, bins, lines, faults and people. An organisation adds its own:

- code prefixes for parts and machines (``IMP`` so that ``IMP-77`` is a part), and
- custom entity types: a name (``Supplier``), a pattern for their ids (``SUP-[0-9]{3,6}``) and an id prefix.

Patterns are deliberately plain. No groups, no alternation, no backreferences, a short length: nothing that can make a
regular expression take exponential time on a chunk of text. The file is edited through the console and read on every
ingest, so a change applies to the next document without a restart.
"""

from __future__ import annotations

import json
import os
import re
import time
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

RESERVED_KINDS = {"Chunk", "Document", "DocumentVersion", "Claim", "Connector", "Machine", "Part", "Ticket", "Bin", "Line", "Fault", "Person", "Plant", "Fix", "Step", "WorkOrder", "ActionEvent"}
MAX_ENTITIES = 20
MAX_PREFIXES = 30
MAX_UNBOUNDED = 2

_KIND = re.compile(r"^[A-Z][A-Za-z]{2,29}$")
_PREFIX = re.compile(r"^[A-Z][A-Z0-9]{1,11}$")
_ID_PREFIX = re.compile(r"^[a-z][a-z0-9-]{1,23}$")
# Characters a pattern may use: literals, classes, escapes of digit/word/space, and the simple counters.
_PATTERN_OK = re.compile(r"^[A-Za-z0-9\-\[\]\\{},+*?._ #/:]{1,80}$")


class SemanticsError(ValueError):
    pass


@dataclass
class CustomEntity:
    kind: str
    pattern: str
    id_prefix: str
    label: str = ""

    def regex(self) -> re.Pattern[str]:
        return re.compile(r"(?<![A-Za-z0-9])(?:" + self.pattern + r")(?![A-Za-z0-9])")


@dataclass
class Semantics:
    part_prefixes: list[str] = field(default_factory=list)
    machine_prefixes: list[str] = field(default_factory=list)
    entities: list[CustomEntity] = field(default_factory=list)
    updated_at: str = ""

    def to_json(self) -> dict[str, Any]:
        return {
            "part_prefixes": self.part_prefixes,
            "machine_prefixes": self.machine_prefixes,
            "entities": [{"kind": e.kind, "label": e.label or e.kind, "pattern": e.pattern, "id_prefix": e.id_prefix} for e in self.entities],
            "updated_at": self.updated_at,
        }


def _clean_prefixes(raw: Any, what: str) -> list[str]:
    if raw in (None, ""):
        return []
    if not isinstance(raw, list) or len(raw) > MAX_PREFIXES:
        raise SemanticsError(f"{what}: a list of at most {MAX_PREFIXES} prefixes")
    out: list[str] = []
    for p in raw:
        p = str(p).strip().upper()
        if not _PREFIX.match(p):
            raise SemanticsError(f"{what}: {p!r} is not a prefix (2 to 12 capital letters or digits, starting with a letter)")
        if p not in out:
            out.append(p)
    return out


def validate(body: Any) -> Semantics:
    """A checked Semantics from request input, or SemanticsError saying exactly what is wrong."""
    if not isinstance(body, dict):
        raise SemanticsError("expected an object")
    sem = Semantics(
        part_prefixes=_clean_prefixes(body.get("part_prefixes"), "part_prefixes"),
        machine_prefixes=_clean_prefixes(body.get("machine_prefixes"), "machine_prefixes"),
    )
    raw = body.get("entities") or []
    if not isinstance(raw, list) or len(raw) > MAX_ENTITIES:
        raise SemanticsError(f"entities: a list of at most {MAX_ENTITIES}")
    seen: set[str] = set()
    for i, e in enumerate(raw):
        if not isinstance(e, dict):
            raise SemanticsError(f"entities[{i}]: expected an object")
        kind = str(e.get("kind") or "").strip()
        pattern = str(e.get("pattern") or "").strip()
        id_prefix = str(e.get("id_prefix") or kind.lower()).strip()
        if not _KIND.match(kind):
            raise SemanticsError(f"entities[{i}].kind: a name of letters starting with a capital, 3 to 30 characters")
        if kind in RESERVED_KINDS:
            raise SemanticsError(f"entities[{i}].kind: {kind} is already a built-in type")
        if kind in seen:
            raise SemanticsError(f"entities[{i}].kind: {kind} is listed twice")
        seen.add(kind)
        if not _ID_PREFIX.match(id_prefix):
            raise SemanticsError(f"entities[{i}].id_prefix: lower-case letters, digits and dashes, 2 to 24 characters")
        if not _PATTERN_OK.match(pattern):
            raise SemanticsError(f"entities[{i}].pattern: up to 80 characters of letters, digits, [ ], \\d \\w, {{n,m}}, + * ? and . only (no groups or alternation)")
        if "(" in pattern or ")" in pattern or "|" in pattern:
            raise SemanticsError(f"entities[{i}].pattern: groups and alternation are not allowed")
        # Each unbounded repeat (+, *, {n,}) multiplies the work on text that almost matches: two is quadratic on a
        # chunk of 800 characters, which is fast; three is cubic, which is not.
        unbounded = len(re.findall(r"(?<!\\)[+*]", pattern)) + len(re.findall(r"\{\d+,\}", pattern))
        if unbounded > MAX_UNBOUNDED:
            raise SemanticsError(f"entities[{i}].pattern: at most {MAX_UNBOUNDED} open-ended repeats (+, *, {{n,}}); use {{n,m}} for the rest")
        try:
            rx = re.compile(pattern)
        except re.error as err:
            raise SemanticsError(f"entities[{i}].pattern: not a valid pattern ({err})") from err
        if rx.fullmatch(""):
            raise SemanticsError(f"entities[{i}].pattern: it matches empty text")
        sem.entities.append(CustomEntity(kind=kind, pattern=pattern, id_prefix=id_prefix, label=str(e.get("label") or kind)[:60]))
    return sem


# --- storage --------------------------------------------------------------------------------------------------------


def _path(org: str) -> Path:
    safe = re.sub(r"[^a-zA-Z0-9._-]+", "-", org or "demo").strip("-")[:64] or "demo"
    root = Path(os.getenv("RIPPLEOPS_SEMANTICS_PATH", "./data/semantics"))
    return root / f"{safe}.json"


def load(org: str | None) -> Semantics:
    """This organisation's semantics (empty when it has set none). A damaged file is ignored, never fatal."""
    p = _path(org or "demo")
    try:
        return validate(json.loads(p.read_text(encoding="utf-8")))
    except (OSError, ValueError):
        return Semantics()


def save(org: str | None, sem: Semantics) -> Semantics:
    p = _path(org or "demo")
    p.parent.mkdir(parents=True, exist_ok=True)
    sem.updated_at = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    p.write_text(json.dumps(sem.to_json(), indent=2), encoding="utf-8")
    return sem
