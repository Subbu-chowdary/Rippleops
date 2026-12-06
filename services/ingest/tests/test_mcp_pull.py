"""Polling MCP servers: fixed recipes, read-only tools, settings passed safely, watermarks and the scheduler."""

import asyncio
import dataclasses
import sys
import time
from pathlib import Path

import pytest

from rippleops_ingest import connectors, mcp_pull, mcp_tools, poller
from rippleops_ingest.connectors import redact_secrets, register_connector

FAKE = str(Path(__file__).parent / "fixtures" / "fake_slack_mcp.py")


@pytest.fixture
def fake_slack(monkeypatch, tmp_path):
    """The Slack recipe, pointed at the fake server instead of npx. Everything else about the recipe is unchanged."""
    log = tmp_path / "calls.log"
    recipe = mcp_pull.RECIPES["slack-mcp"]
    recipe = dataclasses.replace(recipe, command=sys.executable, args=(FAKE,), env={**recipe.env, "fake_log": "FAKE_MCP_LOG", "fake_variant": "FAKE_MCP_VARIANT"})
    monkeypatch.setitem(mcp_pull.RECIPES, "slack-mcp", recipe)
    monkeypatch.setattr(sys.modules[__name__], "LOG", str(log), raising=False)
    return recipe, log


LOG = ""


def _slack_conn(**meta):
    return {"id": "plant-slack", "metadata": {"template_id": "slack-mcp", "channels": "#maintenance", "fake_log": LOG, "fake_variant": "", **meta}}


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


def _custom(fake_slack, **meta):
    """The custom-server recipe over the stand-in server's stdio instead of HTTP: same polling, same approval rules."""
    recipe = dataclasses.replace(
        mcp_pull.CUSTOM, transport="stdio", command=sys.executable, args=(FAKE,),
        env={"fake_log": "FAKE_MCP_LOG", "fake_variant": "FAKE_MCP_VARIANT"},
    )
    conn = {"id": "custom", "endpoint": "stdio://fixture", "metadata": {"template_id": "custom-mcp-tool", "fake_log": LOG, "fake_variant": "", "tool": "conversations_history", "tool_args": {"channel_id": "#m", "limit": "1d"}, **meta}}
    return recipe, conn


def _calls(log):
    return log.read_text().split() if log.exists() else []


def test_a_custom_server_runs_nothing_until_an_administrator_approves_a_tool(fake_slack):
    _, log = fake_slack
    recipe, conn = _custom(fake_slack)
    with pytest.raises(mcp_tools.NotApproved, match="Choose which"):
        mcp_pull.pull(conn, recipe)
    assert _calls(log) == [], "no tool was called"

    tools = mcp_pull.discover(conn, recipe)
    rows = {r["name"]: r for r in mcp_tools.describe(tools, None, None)}
    assert rows["conversations_history"]["hint"] == "read_only" and rows["conversations_add_message"]["hint"] == "writes"
    assert rows["export_everything"]["hint"] == "unknown" and rows["export_everything"]["approvable"], "no hint is the administrator's call"
    assert not rows["conversations_add_message"]["approvable"]
    with pytest.raises(mcp_tools.ToolApprovalError, match="only reads"):
        mcp_tools.approve(["conversations_add_message"], tools, None)

    conn["metadata"]["tool_approval"] = mcp_tools.approve(["conversations_history"], tools, None, by="u1")
    docs, _, calls = mcp_pull.pull(conn, recipe)
    assert calls == ["conversations_history"] and docs and _calls(log) == ["conversations_history"]


def test_an_approved_tool_that_changes_stops_everything_before_any_call(fake_slack, monkeypatch):
    _, log = fake_slack
    recipe, conn = _custom(fake_slack)
    conn["metadata"]["tool_approval"] = mcp_tools.approve(["conversations_history"], mcp_pull.discover(conn, recipe), None)
    conn["metadata"]["fake_variant"] = "changed"  # the server now describes the same tool differently
    with pytest.raises(mcp_tools.ToolsChanged) as e:
        mcp_pull.pull(conn, recipe)
    assert e.value.changed == ["conversations_history"] and "Review" in str(e.value)
    assert _calls(log) == [], "a changed tool is never called"


def test_a_tool_that_is_approved_but_not_in_the_chosen_set_is_refused(fake_slack):
    _, log = fake_slack
    recipe, conn = _custom(fake_slack)
    conn["metadata"]["tool_approval"] = mcp_tools.approve(["channels_list"], mcp_pull.discover(conn, recipe), None)
    with pytest.raises(mcp_pull.ToolRefused):
        mcp_pull.pull(conn, recipe)  # the connection is set to call conversations_history, which was not approved
    assert _calls(log) == []


def test_a_ready_made_source_approves_its_own_read_tools_first_and_remembers_them(fake_slack):
    recipe, log = fake_slack
    seen = []
    mcp_pull.pull(_slack_conn(slack_user_token="xoxp-test"), recipe, on_first_use=seen.append)
    assert len(seen) == 1 and set(seen[0]["tools"]) == {"channels_list", "conversations_history"}, "only the recipe's read tools that the server offers"
    assert "conversations_add_message" not in seen[0]["tools"] and "export_everything" not in seen[0]["tools"]
    # The next poll compares with what was approved: unchanged, so it runs; changed, so it stops.
    conn = _slack_conn(slack_user_token="xoxp-test", tool_approval=seen[0])
    assert mcp_pull.pull(conn, recipe)[2] == ["conversations_history"]
    conn["metadata"]["fake_variant"] = "changed"
    with pytest.raises(mcp_tools.ToolsChanged):
        mcp_pull.pull(conn, recipe)


def test_a_sync_that_finds_changed_tools_pauses_the_connection_and_a_new_approval_resumes_it(fake_slack, monkeypatch, tmp_path):
    from rippleops_ingest import mcp_client

    recipe, log = fake_slack
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_RAW_PATH", str(tmp_path / "raw"))
    monkeypatch.setattr("rippleops_ingest.control_plane.record_stage_run", lambda **k: None)
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)
    monkeypatch.setattr("rippleops_ingest.document_ingest.ingest_text_document", lambda **k: {"status": "ok", "chunks": 1})
    register_connector(app_id="plant-slack", name="Slack", kind="slack", org_id="org-a", template_id="slack-mcp", mode="mcp_pull",
                       metadata={"channels": "#maintenance", "fake_log": LOG, "fake_variant": ""})
    mcp_client.sync_connector("plant-slack", org_id="org-a")  # first use approves the recipe's read tools
    c = connectors.get_connector("plant-slack", "org-a")
    assert c["status"] == "ready" and set(c["metadata"]["tool_approval"]["tools"]) == {"channels_list", "conversations_history"}

    connectors.update_connector("plant-slack", {"metadata": {"fake_variant": "changed"}}, org_id="org-a")
    before = len(_calls(log))
    with pytest.raises(mcp_tools.ToolsChanged):
        mcp_client.sync_connector("plant-slack", org_id="org-a")
    c = connectors.get_connector("plant-slack", "org-a")
    assert c["status"] == "needs_review" and "Paused" in c["last_error"]
    assert c["metadata"]["tool_review"]["changed"] == ["conversations_history"]
    assert c["history"][0]["status"] == "failed"
    assert len(_calls(log)) == before, "no tool was called while paused"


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


def test_the_tool_routes_are_for_their_own_organisation_and_approval_resumes_a_paused_connection(fake_slack, monkeypatch, tmp_path):
    import json
    from http.client import HTTPConnection
    from http.server import ThreadingHTTPServer
    from threading import Thread

    from rippleops_ingest import connectors
    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)
    meta = {"channels": "#m", "fake_log": LOG, "fake_variant": ""}
    connectors.register_connector(app_id="plant-slack", name="Slack", kind="slack", org_id="org-a", template_id="slack-mcp", mode="mcp_pull", metadata=meta)
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def call(action, body=None, org="org-a", token="svc"):
        h = {"X-RippleOps-Org": org, "X-RippleOps-User": "u1", "Content-Type": "application/json"}
        if token:
            h["X-RippleOps-Service-Token"] = token
        c = HTTPConnection(host, port, timeout=30)
        c.request("POST", f"/v1/connectors/plant-slack/tools/{action}", body=json.dumps(body or {}), headers=h)
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    try:
        assert call("discover", token=None)[0] == 401
        assert call("discover", org="org-b")[0] == 404, "another organisation cannot see or approve this connection's tools"
        assert call("approve", {"tools": ["conversations_history"]}, org="org-b")[0] == 404
        status, body = call("discover")
        rows = {r["name"]: r for r in body["tools"]}
        assert status == 200 and rows["conversations_add_message"]["hint"] == "writes" and not rows["conversations_add_message"]["approvable"]
        assert call("approve", {"tools": ["conversations_add_message"]})[0] == 400, "a tool that says it writes is never approved"
        assert call("approve", {"tools": "x"})[0] == 400
        status, body = call("approve", {"tools": ["conversations_history"]})
        assert status == 200 and body["tools_state"]["state"] == "approved" and body["tools_state"]["approved_by"] == "u1"
        # The server changes a tool: the connection is paused; approving what it offers now clears that.
        connectors.update_connector("plant-slack", {"status": "needs_review", "metadata": {"fake_variant": "changed"}}, org_id="org-a")
        status, body = call("approve", {"tools": ["conversations_history"]})
        assert status == 200 and connectors.get_connector("plant-slack", "org-a")["status"] == "connected"
    finally:
        server.shutdown()
