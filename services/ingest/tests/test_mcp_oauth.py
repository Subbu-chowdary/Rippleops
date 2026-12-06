"""Signing in to a remote MCP server: the browser round trip, a kept sign-in, refresh, and what must never leak."""

import json
import os
import socket
import subprocess
import sys
import time
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from pathlib import Path
from threading import Thread
from urllib.parse import parse_qs, urlsplit

import pytest

from rippleops_ingest import connectors, mcp_oauth

FIXTURE = Path(__file__).parent / "fixtures" / "fake_oauth_mcp.py"
RETURN = "http://localhost:5173/app/knowledge/connectors"


def _port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


def _launch(port, log, **env):
    proc = subprocess.Popen(
        [sys.executable, str(FIXTURE)], env={**os.environ, "FAKE_MCP_PORT": str(port), "FAKE_MCP_LOG": str(log), **env},
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
    )
    for _ in range(50):
        try:
            socket.create_connection(("127.0.0.1", port), 0.2).close()
            break
        except OSError:
            time.sleep(0.2)
    return proc


@pytest.fixture
def world(monkeypatch, tmp_path):
    port = _port()
    log = tmp_path / "server.log"
    log.write_text("")
    proc = _launch(port, log)
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_MCP_ALLOWED_HOSTS", "127.0.0.1")
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)
    connectors.register_connector(
        app_id="remote", name="Remote", kind="mcp", org_id="org-a", template_id="custom-mcp-tool", mode="mcp_pull",
        endpoint=f"http://127.0.0.1:{port}/mcp", metadata={"tool": "list_things"},
    )
    from rippleops_ingest.app import Handler

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, hport = server.server_address[:2]

    def call(path, body=None, org="org-a", user="u1", token="svc"):
        h = {"X-RippleOps-Org": org, "X-RippleOps-User": user, "Content-Type": "application/json"}
        if token:
            h["X-RippleOps-Service-Token"] = token
        c = HTTPConnection(host, hport, timeout=60)
        c.request("POST", path, body=json.dumps(body or {}), headers=h)
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    yield call, log, tmp_path, port
    server.shutdown()
    proc.terminate()
    proc.wait(timeout=10)


def _state(url):
    return parse_qs(urlsplit(url).query)["state"][0]


def test_signing_in_round_trip_then_syncs_run_without_a_person(world):
    call, log, tmp, port = world
    status, body = call("/v1/connectors/remote/oauth/start", {"redirect_uri": RETURN})
    assert status == 200 and body["authorize_url"].startswith(f"http://127.0.0.1:{port}/authorize?")
    q = parse_qs(urlsplit(body["authorize_url"]).query)
    assert q["code_challenge_method"] == ["S256"] and q["redirect_uri"] == [RETURN] and q["client_id"] == ["cid"]
    state = q["state"][0]

    assert call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"}, org="org-b")[0] == 404, "another organisation cannot finish it"
    assert call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"}, user="someone-else")[0] == 404, "nor can another person"
    status, body = call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"})
    assert status == 200 and body["signed_in"] is True
    assert call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"})[0] == 404, "a sign-in is used once"

    conn = connectors.get_connector("remote", "org-a")
    assert conn["status"] == "connected" and conn["metadata"]["oauth"]["tokens"]["access_token"] == "at-1"

    # Later, no browser: the stored sign-in is used, and what a browser can see never holds a token.
    status, body = call("/v1/connectors/remote/tools/discover")
    assert status == 200 and {t["name"] for t in body["tools"]} == {"list_things"}
    shown = json.dumps(connectors.redact_secrets(connectors.with_schedule(conn)))
    assert "at-1" not in shown and "rt-1" not in shown and '"signed_in": true' in shown
    assert "token:code" in log.read_text() and "token:refresh" not in log.read_text()


def test_an_expired_token_is_refreshed_and_a_dead_sign_in_asks_a_person(world):
    call, log, tmp, port = world
    state = _state(call("/v1/connectors/remote/oauth/start", {"redirect_uri": RETURN})[1]["authorize_url"])
    assert call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"})[0] == 200
    # The server takes the access token back: the refresh token gets a new one without a person.
    (tmp / "server.log.revoked-at-1").write_text("")
    assert call("/v1/connectors/remote/tools/discover")[0] == 200
    assert connectors.get_connector("remote", "org-a")["metadata"]["oauth"]["tokens"]["access_token"] == "at-2"
    assert "token:refresh" in log.read_text()
    # Now the refresh token is no good either: it needs a person, says so, and calls nothing.
    oauth = connectors.get_connector("remote", "org-a")["metadata"]["oauth"]
    dead = {**oauth["tokens"], "access_token": "at-1", "refresh_token": "gone"}
    connectors.update_connector("remote", {"metadata": {"oauth": {**oauth, "tokens": dead}}}, org_id="org-a")
    status, body = call("/v1/connectors/remote/tools/discover")
    assert status == 409 and body["needs_sign_in"] is True


def test_a_sync_for_a_signed_out_connection_says_needs_reauth(world, monkeypatch):
    from rippleops_ingest import mcp_client

    connectors.update_connector("remote", {"metadata": {"auth_mode": "oauth"}}, org_id="org-a")
    monkeypatch.setattr("rippleops_ingest.control_plane.record_stage_run", lambda **k: None)
    with pytest.raises(mcp_oauth.NeedsSignIn):
        mcp_client.sync_connector("remote", org_id="org-a")
    c = connectors.get_connector("remote", "org-a")
    assert c["status"] == "needs_reauth" and "Sign in" in c["last_error"]


def test_refusing_at_the_sign_in_page_and_a_bad_return_address_end_cleanly(world):
    call, log, tmp, port = world
    assert call("/v1/connectors/remote/oauth/start", {"redirect_uri": "javascript:alert(1)"})[0] == 400
    assert call("/v1/connectors/remote/oauth/start", {"redirect_uri": RETURN}, token=None)[0] == 401
    assert call("/v1/connectors/nope/oauth/start", {"redirect_uri": RETURN})[0] == 404
    assert call("/v1/connectors/remote/oauth/start", {"redirect_uri": RETURN}, org="org-b")[0] == 404
    state = _state(call("/v1/connectors/remote/oauth/start", {"redirect_uri": RETURN})[1]["authorize_url"])
    status, body = call("/v1/connectors/oauth/complete", {"state": state, "error": "access_denied"})
    assert status == 409 and "cancelled or refused" in body["error"]
    assert not (connectors.get_connector("remote", "org-a")["metadata"].get("oauth") or {}).get("tokens")


def test_a_token_endpoint_inside_the_network_is_never_contacted(world):
    """The server's own metadata says where tokens are fetched; a hostile server could point that at an internal address."""
    call, log, tmp, port = world
    port2 = _port()
    proc = _launch(port2, tmp / "s2.log", FAKE_TOKEN_HOST="http://169.254.169.254")
    try:
        connectors.register_connector(
            app_id="hostile", name="Hostile", kind="mcp", org_id="org-a", template_id="custom-mcp-tool", mode="mcp_pull",
            endpoint=f"http://127.0.0.1:{port2}/mcp", metadata={"tool": "list_things"},
        )
        state = _state(call("/v1/connectors/hostile/oauth/start", {"redirect_uri": RETURN})[1]["authorize_url"])
        status, body = call("/v1/connectors/oauth/complete", {"state": state, "code": "good-code"})
        assert status == 502 and "private network" in body["error"]
        assert not (connectors.get_connector("hostile", "org-a")["metadata"].get("oauth") or {}).get("tokens")
    finally:
        proc.terminate()
        proc.wait(timeout=10)
