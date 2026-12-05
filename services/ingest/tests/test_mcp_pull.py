"""Polling MCP servers: fixed recipes, read-only tools, settings passed safely, watermarks and the scheduler."""

import asyncio
import dataclasses
import sys
import time
from pathlib import Path

import pytest

from rippleops_ingest import connectors, mcp_pull, poller
from rippleops_ingest.connectors import redact_secrets, register_connector

FAKE = str(Path(__file__).parent / "fixtures" / "fake_slack_mcp.py")


@pytest.fixture
def fake_slack(monkeypatch, tmp_path):
    """The Slack recipe, pointed at the fake server instead of npx. Everything else about the recipe is unchanged."""
    log = tmp_path / "calls.log"
    recipe = mcp_pull.RECIPES["slack-mcp"]
    recipe = dataclasses.replace(recipe, command=sys.executable, args=(FAKE,), env={**recipe.env, "fake_log": "FAKE_MCP_LOG"})
    monkeypatch.setitem(mcp_pull.RECIPES, "slack-mcp", recipe)
    monkeypatch.setattr(sys.modules[__name__], "LOG", str(log), raising=False)
    return recipe, log


LOG = ""


def _slack_conn(**meta):
    return {"id": "plant-slack", "metadata": {"template_id": "slack-mcp", "channels": "#maintenance", "fake_log": LOG, **meta}}


def test_a_poll_calls_only_read_tools_and_returns_documents(fake_slack, monkeypatch):
    recipe, log = fake_slack
    # The server process gets a minimal environment plus only the settings the recipe maps: the token reaches it,
    # and something set in this process does not.
    monkeypatch.setenv("SLACK_MCP_XOXB_TOKEN", "leaked-from-parent")
    docs, mark, calls = mcp_pull.pull(_slack_conn(slack_user_token="xoxp-test"), recipe)
    assert calls == ["conversations_history"]
    assert log.read_text().split() == ["conversations_history"]
    assert len(docs) == 1 and "MT-9001" in docs[0].text and "signed_in=yes" in docs[0].text and "parent_env=no" in docs[0].text
    assert "window=7d" in docs[0].text, "a first poll looks back a week"
    assert float(mark) > time.time() - 60


def test_the_next_poll_looks_back_only_since_the_last(fake_slack):
    recipe, _ = fake_slack
    docs, _, _ = mcp_pull.pull(_slack_conn(watermark=str(time.time() - 3600)), recipe)
    assert "window=1d" in docs[0].text


def test_a_write_tool_is_refused_before_anything_is_sent():
    class Session:
        sent = []

        async def call_tool(self, name, args):
            self.sent.append(name)

    s = Session()
    caller = mcp_pull.Caller(s, mcp_pull.RECIPES["slack-mcp"].tools)
    with pytest.raises(mcp_pull.ToolRefused):
        asyncio.run(caller.text("conversations_add_message", {"channel_id": "#x", "text": "hi"}))
    assert s.sent == []


def test_custom_servers_may_only_poll_tools_that_read():
    for ok in ["list_issues", "get_page", "search_documents", "read_file", "fetch_records", "query_assets"]:
        assert mcp_pull.is_read_tool(ok), ok
    for bad in ["create_issue", "send_message", "get_and_delete", "list_then_update", "delete_file", "post", "run_command", "exec"]:
        assert not mcp_pull.is_read_tool(bad), bad


def test_missing_settings_are_named(fake_slack):
    recipe, _ = fake_slack
    with pytest.raises(ValueError, match="channels"):
        mcp_pull.pull({"id": "x", "metadata": {"template_id": "slack-mcp"}}, recipe)


def test_the_command_never_comes_from_the_registry(fake_slack):
    conn = _slack_conn()
    conn["command"] = "rm -rf /"
    conn["metadata"]["command"] = "curl evil"
    assert mcp_pull.recipe_for(conn).command == sys.executable  # the fixture's, set in code; the registry's is ignored


def test_tokens_are_redacted_and_server_only_settings_cannot_be_set(monkeypatch, tmp_path):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    conn = register_connector(
        app_id="plant-slack", name="Slack", kind="slack", org_id="org-a", template_id="slack-mcp", mode="mcp_pull",
        metadata={"channels": "#maintenance", "slack_user_token": "xoxp-abc", "github_token": "ghp-x", "api_token": "t",
                  "store_key": "org-b", "watermark": "0", "last_tools_called": ["conversations_add_message"]},
    )
    meta = conn["metadata"]
    assert "store_key" not in meta and "watermark" not in meta and "last_tools_called" not in meta
    shown = redact_secrets(conn)["metadata"]
    assert shown["slack_user_token"] == shown["github_token"] == shown["api_token"] == connectors.REDACTED
    assert shown["channels"] == "#maintenance"


def test_a_sync_ingests_keeps_the_watermark_and_remembers_the_graph(fake_slack, monkeypatch, tmp_path):
    from rippleops_ingest import mcp_client
    from rippleops_ingest.tenant_context import STORE_KEY

    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setattr("rippleops_ingest.control_plane.record_stage_run", lambda **k: None)
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)
    sent = []
    monkeypatch.setenv("RIPPLEOPS_RAW_PATH", str(tmp_path / "raw"))
    monkeypatch.setattr("rippleops_ingest.document_ingest.ingest_text_document", lambda **k: sent.append(k) or {"status": "ok", "chunks": 1})
    register_connector(app_id="plant-slack", name="Slack", kind="slack", org_id="org-a", template_id="slack-mcp",
                       mode="mcp_pull", metadata={"channels": "#maintenance"})
    token = STORE_KEY.set("org-a-key")
    try:
        out = mcp_client.sync_connector("plant-slack", org_id="org-a")
    finally:
        STORE_KEY.reset(token)
    assert out["sync"]["docs"] == 1 and out["sync"]["tools_called"] == ["conversations_history"]
    # The poll went through the ingestion boundary: a chat poll is a report, scoped to the organisation, original kept.
    assert sent[0]["metadata"]["external_id"].startswith("slack:#maintenance:")
    assert sent[0]["metadata"]["evidence_kind"] == "reported" and sent[0]["org_id"] == "org-a"
    assert "MT-9001" in sent[0]["text"] and sent[0]["title"].startswith("Slack #maintenance")
    assert list((tmp_path / "raw" / "org-a" / "plant-slack").glob("*.json")), "the original record is kept"
    meta = connectors.get_connector("plant-slack", "org-a")["metadata"]
    assert meta["store_key"] == "org-a-key" and float(meta["watermark"]) > 0
    assert out["connector"]["status"] == "ready"


def test_the_scheduler_polls_only_what_is_due_and_backs_off(monkeypatch, tmp_path):
    from rippleops_ingest import mcp_client

    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    base = {"template_id": "slack-mcp", "channels": "#m", "store_key": "k"}
    register_connector(app_id="due", name="d", org_id="org-a", template_id="slack-mcp", mode="mcp_pull", metadata={**base, "poll_minutes": 15})
    register_connector(app_id="off", name="o", org_id="org-a", template_id="slack-mcp", mode="mcp_pull", metadata={**base})
    register_connector(app_id="never-synced", name="n", org_id="org-a", template_id="slack-mcp", mode="mcp_pull", metadata={"template_id": "slack-mcp", "channels": "#m", "poll_minutes": 15})
    # store_key is server-only, so set it the way a sync would.
    connectors.update_connector("due", {"metadata": {"store_key": "k"}}, org_id="org-a")
    connectors.update_connector("off", {"metadata": {"store_key": "k"}}, org_id="org-a")
    calls = []

    def boom(cid, org_id=None):
        calls.append((org_id, cid))
        raise RuntimeError("server down")

    monkeypatch.setattr(mcp_client, "sync_connector", boom)
    poller._backoff.clear()
    now = time.time()
    first = poller.poll_once(tmp_path, now)
    assert calls == [("org-a", "due")]
    assert first[0]["status"] == "failed" and first[0]["retry_in_s"] >= 300
    assert poller.poll_once(tmp_path, now + 60) == [], "a failed connector waits before the next try"
    assert len(calls) == 1
    assert poller.due(connectors.get_connector("never-synced", "org-a"), now) == (False, "sync once by hand first")


def test_polling_is_off_unless_switched_on(monkeypatch):
    monkeypatch.delenv("RIPPLEOPS_CONNECTOR_POLL", raising=False)
    assert poller.start() is None


def test_the_catalog_lists_the_mcp_sources():
    ids = {t["id"] for t in connectors.catalog_templates()}
    assert {"slack-mcp", "jira-mcp", "confluence-mcp", "github-mcp", "custom-mcp-tool"} <= ids


def test_the_data_scope_is_chosen_per_connection_and_checked(monkeypatch, tmp_path):
    from http.client import HTTPConnection
    from http.server import ThreadingHTTPServer
    from threading import Thread

    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_ENV", "development")
    monkeypatch.delenv("RIPPLEOPS_SERVICE_TOKEN", raising=False)
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def register(scope):
        import json

        raw = json.dumps({"template_id": "slack-mcp", "app_id": "s", "channels": "#m", "ingest_scope": scope}).encode()
        c = HTTPConnection(host, port, timeout=5)
        c.request("POST", "/v1/connectors", body=raw, headers={"Content-Type": "application/json", "Content-Length": str(len(raw))})
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode()))
        c.close()
        return out

    try:
        status, body = register("references")
        assert status == 200 and body["connector"]["metadata"]["ingest_scope"] == "references"
        assert register("all-of-it")[0] == 400
    finally:
        server.shutdown()
