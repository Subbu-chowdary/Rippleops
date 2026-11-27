import json
from pathlib import Path

import rippleops_mcp.connectors as connectors


def test_register_and_list(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    c = connectors.register_connector(
        app_id="Jira Plant",
        name="Jira",
        kind="jira",
        description="CMMS tickets",
    )
    assert c["id"] == "jira-plant"
    assert c["kind"] == "jira"
    listed = connectors.list_connectors()
    assert len(listed) == 1
    connectors.bump_docs("jira-plant", 2)
    again = connectors.get_connector("jira-plant")
    assert again is not None
    assert again["docs_ingested"] == 2
    raw = json.loads((tmp_path / "registry.json").read_text())
    assert "jira-plant" in raw["connectors"]


def test_kind_fallback(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    c = connectors.register_connector(app_id="x", name="X", kind="unknown-system")
    assert c["kind"] == "custom"
