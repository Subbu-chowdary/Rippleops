"""Catalog + filesystem connector test/sync."""

from __future__ import annotations

import json
from http.client import HTTPConnection
from pathlib import Path
from threading import Thread

import pytest
from http.server import ThreadingHTTPServer

from rippleops_ingest.app import Handler


@pytest.fixture()
def ingest_server(tmp_path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path / "connectors"))
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path / "corpus"))
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "ingest-svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("GRAPH_SERVICE_URL", "http://127.0.0.1:9")  # unused if we only test catalog/test path
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = Thread(target=server.serve_forever, daemon=True)
    thread.start()
    host, port = server.server_address[:2]
    yield f"{host}:{port}", tmp_path
    server.shutdown()


def _request(addr: str, method: str, path: str, body: dict | None = None, headers: dict | None = None):
    conn = HTTPConnection(addr, timeout=30)
    raw = json.dumps(body or {}).encode()
    hdrs = {"Content-Type": "application/json", "Content-Length": str(len(raw)), "X-RippleOps-Service-Token": "ingest-svc"}
    if headers:
        hdrs.update(headers)
    conn.request(method, path, body=raw, headers=hdrs)
    resp = conn.getresponse()
    data = resp.read()
    conn.close()
    return resp.status, json.loads(data.decode() or "{}")


def test_catalog(ingest_server):
    addr, _ = ingest_server
    status, body = _request(addr, "GET", "/v1/connectors/catalog")
    assert status == 200
    assert any(c["id"] == "custom-mcp" for c in body["catalog"])
    assert any(c["id"] == "filesystem" for c in body["catalog"])


def test_filesystem_register_test(ingest_server):
    addr, tmp = ingest_server
    folder = tmp / "docs"
    folder.mkdir()
    (folder / "note.md").write_text("# Hello\nWorkspace knowledge sample.", encoding="utf-8")
    status, body = _request(
        addr,
        "POST",
        "/v1/connectors",
        {
            "template_id": "filesystem",
            "app_id": "fs-main",
            "name": "Local docs",
            "path": str(folder),
        },
        headers={"X-RippleOps-Org": "org-test"},
    )
    assert status == 200
    assert body["connector"]["kind"] == "filesystem"
    assert body["connector"]["status"] == "setup_incomplete"

    status, body = _request(
        addr,
        "POST",
        "/v1/connectors/fs-main/test",
        {},
        headers={"X-RippleOps-Org": "org-test"},
    )
    assert status == 200
    assert body["ready"] is True
