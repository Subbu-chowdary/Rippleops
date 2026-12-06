"""Which tools of an MCP server may run, who approved them, and noticing when they change.

An MCP server describes its tools, and a client cannot tell whether the description is true. A tool's "read only" flag
is a hint: the specification says clients should treat it as untrusted unless they trust the server. So:

- an administrator chooses the tools, and only those ever run;
- the server's hint informs that choice and can refuse it (a tool that says it changes data is never approved, because
  RippleOps only reads from sources), but a hint never approves anything;
- each approved tool is fingerprinted (name, description, inputs and hints). If a tool later differs, or disappears, the
  connection stops calling the server until an administrator reviews the difference. A server must not be able to
  change what a tool does after it was approved (the "rug pull").

Everything here is pure; mcp_pull.py supplies the live tool list.
"""

from __future__ import annotations

import hashlib
import json
import time
from dataclasses import dataclass, field
from typing import Any

HINT_READ_ONLY = "read_only"  # the server says the tool only reads
HINT_WRITES = "writes"  # the server says the tool can change data
HINT_UNKNOWN = "unknown"  # the server says nothing

MAX_TOOLS = 200


class ToolApprovalError(ValueError):
    """The approval cannot be made; the message says why and is safe to show."""


class NotApproved(Exception):
    """No tool of this server has been approved yet, so nothing is called."""


class ToolsChanged(Exception):
    """An approved tool differs from what was approved, or is gone. Nothing is called until it is reviewed."""

    def __init__(self, changed: list[str], removed: list[str]):
        self.changed, self.removed = changed, removed
        bits = []
        if changed:
            bits.append(f"{_names(changed)} changed")
        if removed:
            bits.append(f"{_names(removed)} no longer offered")
        super().__init__("Paused: " + " and ".join(bits) + " since the tools were approved. Review them in Sources.")


def _names(xs: list[str]) -> str:
    return ", ".join(xs[:3]) + (f" and {len(xs) - 3} more" if len(xs) > 3 else "")


def plain(tool: Any) -> dict[str, Any]:
    """A tool from the SDK (or already a dict) as plain data, keeping only what identifies and describes it."""
    if hasattr(tool, "model_dump"):
        tool = tool.model_dump(mode="json", exclude_none=True, by_alias=True)
    keep = ("name", "title", "description", "inputSchema", "annotations")
    return {k: tool[k] for k in keep if k in tool and tool[k] not in (None, {}, "")}


def hint_of(tool: dict[str, Any]) -> str:
    """What the server says about the tool. Only a hint: see the module note."""
    a = tool.get("annotations") or {}
    if a.get("readOnlyHint") is True:
        return HINT_READ_ONLY
    if a.get("readOnlyHint") is False or a.get("destructiveHint") is True:
        return HINT_WRITES
    return HINT_UNKNOWN


def fingerprint(tool: dict[str, Any]) -> str:
    """A short, stable hash of everything a person approved: its name, description, inputs and the server's hints."""
    body = json.dumps(plain(tool), sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return hashlib.sha256(body.encode()).hexdigest()[:16]


def params_of(tool: dict[str, Any]) -> list[str]:
    props = (tool.get("inputSchema") or {}).get("properties") or {}
    return sorted(str(k) for k in props)[:20]


def describe(tools: list[dict[str, Any]], approval: dict[str, Any] | None, allowed_by_recipe: frozenset[str] | None) -> list[dict[str, Any]]:
    """The tools of a server as the review screen shows them: the hint, whether this one may be approved, what was approved."""
    approved = (approval or {}).get("tools") or {}
    out = []
    for t in sorted(tools, key=lambda x: x.get("name", "")):
        name = t.get("name", "")
        ok, why = approvable(t, allowed_by_recipe)
        out.append({
            "name": name,
            "description": str(t.get("description") or "")[:400],
            "params": params_of(t),
            "hint": hint_of(t),
            "approvable": ok,
            "reason": why,
            "approved": name in approved,
            "changed": name in approved and approved[name] != fingerprint(t),
        })
    return out


def approvable(tool: dict[str, Any], allowed_by_recipe: frozenset[str] | None) -> tuple[bool, str]:
    """May an administrator approve this tool? RippleOps only reads from a source, so a tool that says it writes is out,
    and for a ready-made source only the read tools its recipe uses are in."""
    name = tool.get("name", "")
    if allowed_by_recipe is not None and name not in allowed_by_recipe:
        return False, "RippleOps does not use this tool for this source"
    if hint_of(tool) == HINT_WRITES:
        return False, "The server says this tool can change data, and RippleOps only reads from sources"
    return True, ""


def approve(names: list[str], tools: list[dict[str, Any]], allowed_by_recipe: frozenset[str] | None, by: str = "") -> dict[str, Any]:
    """The approval record for the chosen tools, or ToolApprovalError saying which one cannot be approved."""
    if not names:
        raise ToolApprovalError("choose at least one tool")
    if len(names) > MAX_TOOLS:
        raise ToolApprovalError("too many tools")
    live = {t["name"]: t for t in tools if t.get("name")}
    chosen: dict[str, str] = {}
    for n in dict.fromkeys(names):
        t = live.get(n)
        if t is None:
            raise ToolApprovalError(f"the server does not offer a tool called {n!r}")
        ok, why = approvable(t, allowed_by_recipe)
        if not ok:
            raise ToolApprovalError(f"{n}: {why}")
        chosen[n] = fingerprint(t)
    return {"tools": chosen, "approved_by": by, "approved_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}


@dataclass
class Review:
    changed: list[str] = field(default_factory=list)
    removed: list[str] = field(default_factory=list)

    @property
    def clean(self) -> bool:
        return not self.changed and not self.removed


def compare(approval: dict[str, Any], tools: list[dict[str, Any]]) -> Review:
    """Approved tools against the server's tools today: which differ, and which are gone. New tools are not a change:
    they are simply not approved, so they never run."""
    live = {t["name"]: t for t in tools if t.get("name")}
    r = Review()
    for name, fp in (approval.get("tools") or {}).items():
        t = live.get(name)
        if t is None:
            r.removed.append(name)
        elif fingerprint(t) != fp:
            r.changed.append(name)
    r.changed.sort()
    r.removed.sort()
    return r


def trust_on_first_use(recipe_tools: frozenset[str], tools: list[dict[str, Any]]) -> dict[str, Any]:
    """A ready-made source calls only the read tools its recipe names, so the first poll approves exactly those, as
    found, and remembers them. The administrator can narrow the set afterwards. Tools that say they write are left out."""
    live = {t["name"]: t for t in tools if t.get("name")}
    chosen = {n: fingerprint(live[n]) for n in sorted(recipe_tools) if n in live and hint_of(live[n]) != HINT_WRITES}
    if not chosen:
        raise NotApproved("this server offers none of the read tools RippleOps uses for this source")
    return {"tools": chosen, "approved_by": "", "approved_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "first_use": True}
