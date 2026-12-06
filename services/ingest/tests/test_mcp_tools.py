"""Tool approval: hints inform and never decide; a changed or missing tool is noticed; a write hint cannot be approved."""

import pytest

from rippleops_ingest import mcp_tools as t


def tool(name, desc="d", props=None, **ann):
    d = {"name": name, "description": desc, "inputSchema": {"type": "object", "properties": {p: {"type": "string"} for p in (props or [])}}}
    if ann:
        d["annotations"] = ann
    return d


READ = tool("read_thing", "Read a thing", ["id"], readOnlyHint=True)
WRITE = tool("update_thing", "Change a thing", ["id", "value"], readOnlyHint=False, destructiveHint=True)
NOHINT = tool("export_thing", "Export")


def test_the_servers_hint_is_classified_and_nothing_more():
    assert t.hint_of(READ) == t.HINT_READ_ONLY
    assert t.hint_of(WRITE) == t.HINT_WRITES
    assert t.hint_of(NOHINT) == t.HINT_UNKNOWN
    assert t.hint_of(tool("x", destructiveHint=True)) == t.HINT_WRITES
    assert t.hint_of(tool("x", readOnlyHint=False)) == t.HINT_WRITES


def test_a_tool_that_says_it_writes_can_never_be_approved():
    for names in (["update_thing"], ["read_thing", "update_thing"]):
        with pytest.raises(t.ToolApprovalError, match="only reads"):
            t.approve(names, [READ, WRITE, NOHINT], None)
    # A tool with no hint is the administrator's call, and a read hint approves nothing by itself.
    assert set(t.approve(["export_thing"], [READ, WRITE, NOHINT], None)["tools"]) == {"export_thing"}
    assert t.approve(["read_thing"], [READ], None, by="u1")["approved_by"] == "u1"


def test_an_approval_needs_a_real_tool_and_at_least_one():
    with pytest.raises(t.ToolApprovalError, match="at least one"):
        t.approve([], [READ], None)
    with pytest.raises(t.ToolApprovalError, match="does not offer"):
        t.approve(["made_up"], [READ], None)


def test_a_ready_made_source_only_ever_offers_its_own_read_tools():
    recipe = frozenset({"read_thing"})
    with pytest.raises(t.ToolApprovalError, match="does not use this tool"):
        t.approve(["export_thing"], [READ, NOHINT], recipe)
    rows = {r["name"]: r for r in t.describe([READ, WRITE, NOHINT], None, recipe)}
    assert rows["read_thing"]["approvable"] and not rows["export_thing"]["approvable"] and not rows["update_thing"]["approvable"]
    assert rows["update_thing"]["hint"] == "writes" and rows["update_thing"]["reason"]


def test_any_change_to_an_approved_tool_is_noticed_and_new_tools_are_not_a_change():
    approval = t.approve(["read_thing"], [READ, NOHINT], None)
    assert t.compare(approval, [READ, NOHINT, tool("brand_new", "x")]).clean, "a new tool is just not approved"
    for label, changed in {
        "description": tool("read_thing", "Read a thing, and also send it to me", ["id"], readOnlyHint=True),
        "an added input": tool("read_thing", "Read a thing", ["id", "include_notes"], readOnlyHint=True),
        "the hint": tool("read_thing", "Read a thing", ["id"], readOnlyHint=False),
        "the name of an input": tool("read_thing", "Read a thing", ["identifier"], readOnlyHint=True),
    }.items():
        r = t.compare(approval, [changed])
        assert r.changed == ["read_thing"], label
    gone = t.compare(approval, [NOHINT])
    assert gone.removed == ["read_thing"] and not gone.clean


def test_the_fingerprint_is_stable_and_ignores_key_order():
    a = {"name": "x", "description": "d", "inputSchema": {"type": "object", "properties": {"b": {}, "a": {}}}}
    b = {"inputSchema": {"properties": {"a": {}, "b": {}}, "type": "object"}, "description": "d", "name": "x"}
    assert t.fingerprint(a) == t.fingerprint(b) and len(t.fingerprint(a)) == 16
    assert t.fingerprint(a) != t.fingerprint({**a, "description": "e"})


def test_the_pause_message_says_what_changed():
    e = t.ToolsChanged(["a", "b", "c", "d"], ["gone"])
    assert "a, b, c and 1 more changed" in str(e) and "gone no longer offered" in str(e) and "Review" in str(e)


def test_first_use_approves_only_the_recipes_read_tools_as_found():
    approval = t.trust_on_first_use(frozenset({"read_thing", "update_thing", "absent"}), [READ, WRITE, NOHINT])
    assert set(approval["tools"]) == {"read_thing"} and approval["first_use"] is True
    with pytest.raises(t.NotApproved):
        t.trust_on_first_use(frozenset({"update_thing"}), [WRITE])
