"""Ingest HTTP mutation auth + org header precedence."""

from __future__ import annotations

import json
from http.client import HTTPConnection
from threading import Thread

import pytest

from rippleops_ingest.app import Handler
from http.server import ThreadingHTTPServer


@pytest.fixture()
def ingest_server(tmp_path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path / "connectors"))
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path / "corpus"))
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "ingest-svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    host, port = server.server_address[:2]
    yield f"{host}:{port}"
    server.shutdown()


def _request(addr: str, method: str, path: str, body: dict | None = None, headers: dict | None = None):
    conn = HTTPConnection(addr, timeout=5)
    raw = json.dumps(body or {}).encode()
    hdrs = {"Content-Type": "application/json", "Content-Length": str(len(raw))}
    if headers:
        hdrs.update(headers)
    conn.request(method, path, body=raw, headers=hdrs)
    resp = conn.getresponse()
    data = resp.read()
    conn.close()
    return resp.status, json.loads(data.decode() or "{}")


def test_healthz_open(ingest_server):
    status, body = _request(ingest_server, "GET", "/healthz")
    assert status == 200
    assert body["service"] == "ingest"


def test_connectors_require_token(ingest_server):
    status, body = _request(ingest_server, "POST", "/v1/connectors", {"app_id": "jira", "name": "Jira"})
    assert status == 401
    status, body = _request(
        ingest_server,
        "POST",
        "/v1/connectors",
        {"app_id": "jira", "name": "Jira", "org_id": "body-org"},
        headers={"X-RippleOps-Service-Token": "ingest-svc", "X-RippleOps-Org": "header-org"},
    )
    assert status == 200
    assert body["org_id"] == "header-org"
    assert body["connector"]["org_id"] == "header-org"


def test_header_org_beats_body(ingest_server):
    status, body = _request(
        ingest_server,
        "GET",
        "/v1/connectors",
        headers={"X-RippleOps-Service-Token": "ingest-svc", "X-RippleOps-Org": "org-a"},
    )
    assert status == 200
    assert body["org_id"] == "org-a"
