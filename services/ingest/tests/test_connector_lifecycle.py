"""A connection's life: sync history, when the next sync is, and disconnecting it."""

import json
import time
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from threading import Thread

import pytest

from rippleops_ingest import connectors, mcp_client
from rippleops_ingest.connectors import register_connector


@pytest.fixture(autouse=True)
def _registry(monkeypatch, tmp_path):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setattr("rippleops_ingest.control_plane.record_stage_run", lambda **k: None)
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)


def _slack(org="org-a", **meta):
    return register_connector(app_id="plant-slack", name="Slack", kind="slack", org_id=org, template_id="slack-mcp", mode="mcp_pull", metadata={"channels": "#m", **meta})


def test_every_sync_is_remembered_newest_first_and_capped(monkeypatch):
    _slack()
    outcomes = iter([{"docs": 3, "chunks": 9}, RuntimeError("server down " + "x" * 400), {"docs": 1, "chunks": 2}])

    def fake(conn, recipe, org_id, job_id=""):
        o = next(outcomes)
        if isinstance(o, Exception):
            raise o
        return o

    monkeypatch.setattr(mcp_client, "_sync_recipe", fake)
    mcp_client.sync_connector("plant-slack", org_id="org-a")
    with pytest.raises(RuntimeError):
        mcp_client.sync_connector("plant-slack", org_id="org-a")
    mcp_client.sync_connector("plant-slack", org_id="org-a")
    h = connectors.get_connector("plant-slack", "org-a")["history"]
    assert [r["status"] for r in h] == ["ok", "failed", "ok"]
    assert h[0]["docs"] == 1 and h[2]["docs"] == 3 and h[2]["chunks"] == 9
    assert h[1]["error"].startswith("server down") and len(h[1]["error"]) == 300
    assert all(r["job_id"].startswith("sync-") and "at" in r and "seconds" in r for r in h)

    for _ in range(connectors.HISTORY_LIMIT + 5):
        connectors.record_history("plant-slack", {"status": "ok", "docs": 0}, "org-a")
    assert len(connectors.get_connector("plant-slack", "org-a")["history"]) == connectors.HISTORY_LIMIT


def test_a_failed_sync_leaves_the_connection_in_error_with_the_reason(monkeypatch):
    _slack()
    monkeypatch.setattr(mcp_client, "_sync_recipe", lambda *a, **k: (_ for _ in ()).throw(ValueError("channel not found")))
    with pytest.raises(ValueError):
        mcp_client.sync_connector("plant-slack", org_id="org-a")
    c = connectors.get_connector("plant-slack", "org-a")
    assert c["status"] == "error" and c["last_error"] == "channel not found"


def test_the_next_sync_is_shown_only_when_one_will_happen(monkeypatch):
    monkeypatch.delenv("RIPPLEOPS_CONNECTOR_POLL", raising=False)
    c = _slack(poll_minutes=30)
    connectors.update_connector("plant-slack", {"metadata": {"store_key": "k"}, "last_sync_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - 600))}, org_id="org-a")
    c = connectors.get_connector("plant-slack", "org-a")
    assert connectors.with_schedule(c)["next_sync_at"] is None, "the scheduler is off"

    monkeypatch.setenv("RIPPLEOPS_CONNECTOR_POLL", "on")
    nxt = connectors.with_schedule(c)["next_sync_at"]
    assert nxt is not None
    due = time.mktime(time.strptime(nxt, "%Y-%m-%dT%H:%M:%SZ")) - time.timezone
    assert abs(due - (time.time() - 600 + 30 * 60)) < 5, "last sync plus the interval"

    # No interval, or never synced by hand: nothing is scheduled, so nothing is promised.
    _slack(org="org-b")
    assert connectors.with_schedule(connectors.get_connector("plant-slack", "org-b"))["next_sync_at"] is None
    register_connector(app_id="docs", name="Docs", kind="filesystem", org_id="org-a", metadata={"path": "/x"})
    assert connectors.with_schedule(connectors.get_connector("docs", "org-a"))["next_sync_at"] is None


def test_disconnecting_removes_the_connection_and_only_for_its_organisation():
    _slack("org-a")
    _slack("org-b")
    assert connectors.delete_connector("plant-slack", "org-b") is True
    assert connectors.get_connector("plant-slack", "org-b") is None
    assert connectors.get_connector("plant-slack", "org-a") is not None, "another organisation's is untouched"
    assert connectors.delete_connector("plant-slack", "org-b") is False


def test_the_delete_route_needs_the_service_token_and_says_what_stays(monkeypatch):
    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    _slack("org-a", slack_user_token="xoxp-SENSITIVE")
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def call(method, path, org="org-a", token="svc"):
        h = {"X-RippleOps-Org": org}
        if token:
            h["X-RippleOps-Service-Token"] = token
        c = HTTPConnection(host, port, timeout=5)
        c.request(method, path, headers=h)
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    try:
        assert call("DELETE", "/v1/connectors/plant-slack", token=None)[0] == 401
        assert call("DELETE", "/v1/connectors/plant-slack", org="org-b")[0] == 404, "not found for another organisation"
        assert call("DELETE", "/v1/connectors/catalog")[0] == 404
        status, body = call("GET", "/v1/connectors/plant-slack")
        assert status == 200 and "xoxp-SENSITIVE" not in json.dumps(body), "the sign-in detail is never returned"
        status, body = call("DELETE", "/v1/connectors/plant-slack")
        assert status == 200 and body["removed"] == "plant-slack" and "already added" in body["note"]
        assert call("GET", "/v1/connectors/plant-slack")[0] == 404
        assert call("DELETE", "/v1/connectors/plant-slack")[0] == 404
    finally:
        server.shutdown()
