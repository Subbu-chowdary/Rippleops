import json
from pathlib import Path

import rippleops_mcp.connectors as connectors


def test_register_and_list(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_ORG_ID", "org-a")
    c = connectors.register_connector(
        app_id="Jira Plant",
        name="Jira",
        kind="jira",
        description="CMMS tickets",
        org_id="org-a",
    )
    assert c["id"] == "jira-plant"
    assert c["kind"] == "jira"
    assert c["org_id"] == "org-a"
    listed = connectors.list_connectors("org-a")
    assert len(listed) == 1
    connectors.bump_docs("jira-plant", 2, org_id="org-a")
    again = connectors.get_connector("jira-plant", org_id="org-a")
    assert again is not None
    assert again["docs_ingested"] == 2
    raw = json.loads((tmp_path / "org-a" / "registry.json").read_text())
    assert "jira-plant" in raw["connectors"]
    # Isolation: other org empty
    assert connectors.list_connectors("org-b") == []


def test_kind_fallback(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    c = connectors.register_connector(app_id="x", name="X", kind="unknown-system", org_id="demo")
    assert c["kind"] == "custom"
