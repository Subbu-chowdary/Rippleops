import json
from pathlib import Path

import httpx

from rippleops_ingest.document_ingest import ingest_text_document, stage_document
from rippleops_ingest.embeddings import MockEmbedder


def test_stage_document(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path))
    path = stage_document(
        connector_id="jira",
        title="MT-2001",
        text="Pressure drop on LINE3-COMP. Replace seal.",
        metadata={"ticket": "MT-2001"},
    )
    assert path.exists()
    assert "connectors/jira" in str(path).replace("\\", "/")
    assert "Pressure drop" in path.read_text()


def test_ingest_text_document(tmp_path: Path, monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "test-svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "development")

    calls = {}

    def handler(request: httpx.Request) -> httpx.Response:
        calls["url"] = str(request.url)
        body = json.loads(request.content.decode())
        calls["body"] = body
        assert body["chunks"]
        assert any(c.get("mentions") and any("connector:jira" in m for m in c["mentions"]) for c in body["chunks"])
        return httpx.Response(200, json={"status": "ok"})

    transport = httpx.MockTransport(handler)

    def fake_post(url, **kwargs):
        with httpx.Client(transport=transport) as c:
            return c.post(url, **kwargs)

    monkeypatch.setattr(httpx, "post", fake_post)

    result = ingest_text_document(
        connector_id="jira",
        title="Seal ticket",
        text="LINE3-COMP pressure drop fixed with SEAL-DV-22 after compressor seal leak on discharge valve.",
        embedder=MockEmbedder(768),
        stage=True,
    )
    assert result["status"] == "ok"
    assert result["chunks"] >= 1
    assert "ingest/batch" in calls["url"]


def test_a_document_reaches_the_graph_with_typed_relationships(tmp_path: Path, monkeypatch):
    """No language model anywhere: rules turn a ticket log into entities and typed edges in the graph batch."""
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("RIPPLEOPS_EXTRACT_MODE", "rules")
    monkeypatch.setenv("GEMINI_API_KEY", "")
    sent = {}

    def handler(request: httpx.Request) -> httpx.Response:
        sent["body"] = json.loads(request.content.decode())
        return httpx.Response(200, json={"status": "ok"})

    def fake_post(url, **kwargs):
        with httpx.Client(transport=httpx.MockTransport(handler)) as c:
            return c.post(url, **kwargs)

    monkeypatch.setattr(httpx, "post", fake_post)
    ingest_text_document(
        connector_id="cmms",
        title="Ticket export",
        text="Ticket MT-7001: PUMP-4 bearing noise. Resolved by replacing bearing BRG-6206. Handled by Meena.",
        stage=False,
    )
    body = sent["body"]
    typed = {(e["from"], e["type"], e["to"]) for e in body["edges"] if e["type"] not in {"MENTIONS", "FROM", "FROM_CONNECTOR", "HAS_VERSION", "FROM_VERSION"}}
    assert ("MT-7001", "REPORTED_ON", "machine-pump-4") in typed
    assert ("MT-7001", "USES_PART", "part-brg-6206") in typed
    assert ("MT-7001", "HANDLED_BY", "person-meena") in typed
    ids = {e["id"] for e in body["entities"]}
    assert {"MT-7001", "machine-pump-4", "part-brg-6206", "person-meena", "fault-bearing-noise"} <= ids
