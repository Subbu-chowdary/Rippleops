"""A custom server's address cannot be used to reach what only this service can reach."""

import asyncio
import json
import socket
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import Thread

import pytest

from rippleops_ingest import url_guard
from rippleops_ingest.url_guard import UnsafeEndpoint, check_url


@pytest.fixture(autouse=True)
def _clean(monkeypatch):
    for v in ("RIPPLEOPS_MCP_ALLOW_PRIVATE", "RIPPLEOPS_MCP_ALLOWED_HOSTS", "RIPPLEOPS_ENV"):
        monkeypatch.delenv(v, raising=False)


def _resolves(monkeypatch, mapping):
    def fake(host, port, type=0, **k):
        if host not in mapping:
            raise socket.gaierror("no such host")
        return [(socket.AF_INET6 if ":" in a else socket.AF_INET, type, 0, "", (a, port)) for a in mapping[host]]

    monkeypatch.setattr(url_guard.socket, "getaddrinfo", fake)


@pytest.mark.parametrize("url", [
    "https://127.0.0.1/mcp", "https://localhost/mcp", "http://[::1]/mcp", "https://10.0.0.5/mcp", "https://192.168.1.10:8443/mcp",
    "https://172.16.0.1/", "https://169.254.169.254/latest/meta-data/", "https://100.64.0.1/", "https://0.0.0.0/",
    "https://[::ffff:127.0.0.1]/", "https://[fe80::1]/", "https://2130706433/", "https://metadata.google.internal/",
])
def test_internal_addresses_are_refused(url):
    with pytest.raises(UnsafeEndpoint):
        check_url(url)


def test_a_name_is_checked_by_every_address_it_resolves_to(monkeypatch):
    _resolves(monkeypatch, {"good.example": ["93.184.216.34"], "mixed.example": ["93.184.216.34", "10.1.2.3"], "meta.example": ["169.254.169.254"]})
    assert check_url("https://good.example/mcp") == "https://good.example/mcp"
    for bad in ("https://mixed.example/mcp", "https://meta.example/mcp"):
        with pytest.raises(UnsafeEndpoint, match="private network"):
            check_url(bad)
    with pytest.raises(UnsafeEndpoint, match="Could not find"):
        check_url("https://nowhere.example/")


def test_the_shape_of_the_address_is_checked(monkeypatch):
    _resolves(monkeypatch, {"good.example": ["93.184.216.34"]})
    for bad in ("", "ftp://good.example/", "https:///x", "https://user:pw@good.example/", "file:///etc/passwd", "https://good.example:notaport/"):
        with pytest.raises(UnsafeEndpoint):
            check_url(bad)
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    with pytest.raises(UnsafeEndpoint, match="https"):
        check_url("http://good.example/")


def test_an_operator_can_allow_one_internal_host_and_a_developer_all_but_not_in_production(monkeypatch):
    with pytest.raises(UnsafeEndpoint):
        check_url("https://10.0.0.5/mcp")
    monkeypatch.setenv("RIPPLEOPS_MCP_ALLOWED_HOSTS", "plant-mcp.local, 10.0.0.5")
    check_url("https://10.0.0.5/mcp")
    with pytest.raises(UnsafeEndpoint):
        check_url("https://10.0.0.6/mcp")
    monkeypatch.delenv("RIPPLEOPS_MCP_ALLOWED_HOSTS")
    monkeypatch.setenv("RIPPLEOPS_MCP_ALLOW_PRIVATE", "on")
    check_url("http://127.0.0.1:9/mcp")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    with pytest.raises(UnsafeEndpoint):
        check_url("https://127.0.0.1/mcp")


def test_a_redirect_to_an_internal_address_is_refused_on_the_hop(monkeypatch):
    """A public-looking server answers with a redirect to the metadata address: the client must not follow it."""
    hits = []

    class Redirect(BaseHTTPRequestHandler):
        def do_GET(self):
            hits.append(self.path)
            self.send_response(302)
            self.send_header("Location", "http://169.254.169.254/latest/meta-data/")
            self.end_headers()

        def log_message(self, *a):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Redirect)
    Thread(target=server.serve_forever, daemon=True).start()
    port = server.server_address[1]
    # Pretend the first hop is a public host so only the redirect target is judged.
    real = url_guard.check_url

    def first_hop_public(u):
        return u if u.startswith(f"http://127.0.0.1:{port}") else real(u)

    monkeypatch.setattr(url_guard, "check_url", first_hop_public)

    async def go():
        async with url_guard.guarded_client() as c:
            await c.get(f"http://127.0.0.1:{port}/mcp")

    try:
        with pytest.raises(UnsafeEndpoint):
            asyncio.run(go())
    finally:
        server.shutdown()
    assert hits == ["/mcp"], "the first hop was made, the redirect was never followed"


def test_the_client_ignores_proxy_settings_from_the_environment(monkeypatch):
    monkeypatch.setenv("HTTPS_PROXY", "http://proxy.invalid:3128")

    async def go():
        async with url_guard.guarded_client() as c:
            return c._trust_env

    assert asyncio.run(go()) is False


def test_the_probe_and_register_routes_refuse_internal_addresses_and_need_the_token(monkeypatch, tmp_path):
    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.setattr("rippleops_ingest.control_plane.upsert_control_connector", lambda *a, **k: None)
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def post(path, body, token="svc"):
        h = {"X-RippleOps-Org": "org-a", "Content-Type": "application/json"}
        if token:
            h["X-RippleOps-Service-Token"] = token
        c = HTTPConnection(host, port, timeout=10)
        c.request("POST", path, body=json.dumps(body), headers=h)
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    try:
        assert post("/v1/connectors/probe", {"endpoint": "https://169.254.169.254/"}, token=None)[0] == 401
        status, body = post("/v1/connectors/probe", {"endpoint": "https://169.254.169.254/latest/meta-data/"})
        assert status == 400 and "private network" in body["error"]
        assert post("/v1/connectors/probe", {"endpoint": "https://localhost:8080/mcp", "auth_headers": {"Authorization": "Bearer s3cret-value"}})[0] == 400
        assert post("/v1/connectors/probe", {"endpoint": ""})[0] == 400
        status, body = post("/v1/connectors", {"template_id": "custom-mcp-tool", "app_id": "evil", "name": "x", "endpoint": "https://10.0.0.5/mcp", "tool": "t"})
        assert status == 400 and "private network" in body["error"]
        assert "evil" not in json.dumps(post("/v1/connectors/probe", {"endpoint": "https://10.0.0.5/"})[1])
    finally:
        server.shutdown()


def test_the_probe_reads_the_tools_of_a_real_server_when_its_host_is_allowed(monkeypatch, tmp_path):
    import os
    import subprocess
    import sys
    import time
    from pathlib import Path

    from rippleops_ingest.app import Handler

    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    mcp_port = s.getsockname()[1]
    s.close()
    fixture = Path(__file__).parent / "fixtures" / "fake_http_mcp.py"
    proc = subprocess.Popen([sys.executable, str(fixture)], env={**os.environ, "FAKE_MCP_PORT": str(mcp_port)}, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def probe(endpoint):
        c = HTTPConnection(host, port, timeout=30)
        c.request("POST", "/v1/connectors/probe", body=json.dumps({"endpoint": endpoint}), headers={"X-RippleOps-Org": "org-a", "X-RippleOps-Service-Token": "svc", "Content-Type": "application/json"})
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    try:
        for _ in range(50):
            try:
                socket.create_connection(("127.0.0.1", mcp_port), 0.2).close()
                break
            except OSError:
                time.sleep(0.2)
        url = f"http://127.0.0.1:{mcp_port}/mcp"
        assert probe(url)[0] == 400, "refused by default: it is this machine"
        monkeypatch.setenv("RIPPLEOPS_MCP_ALLOWED_HOSTS", "127.0.0.1")
        status, body = probe(url)
        assert status == 200 and body["reachable"] and body["tool_count"] == 2
        rows = {t["name"]: t for t in body["tools"]}
        assert rows["list_things"]["approvable"] and rows["delete_thing"]["hint"] == "writes" and not rows["delete_thing"]["approvable"]
    finally:
        server.shutdown()
        proc.terminate()
        proc.wait(timeout=10)
