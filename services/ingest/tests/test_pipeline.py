from __future__ import annotations

import json
from pathlib import Path

import httpx
import pytest

from rippleops_ingest.chunker import chunk_document
from rippleops_ingest.embeddings import MockEmbedder, _fit_dims, make_embedder
from rippleops_ingest.extract import extract_from_text
from rippleops_ingest.parse import parse_corpus
from rippleops_ingest.pipeline import run_pipeline

ROOT = Path(__file__).resolve().parents[3]
CORPUS = ROOT / "data" / "corpus"


def test_parse_corpus_has_docs():
    docs = parse_corpus(CORPUS)
    assert len(docs) >= 2
    assert any("pressure" in d.text.lower() or "seal" in d.text.lower() for d in docs)


def test_chunk_and_extract():
    docs = parse_corpus(CORPUS)
    chunks = chunk_document(docs[0])
    assert chunks
    ex = extract_from_text(chunks[0].text + " LINE3-COMP SEAL-DV-22 MT-1042 pressure drop bin B-14", chunks[0].id)
    assert any(e["labels"] == ["Machine"] or e["labels"] == ["Part"] for e in ex.entities)


def test_mock_embedder_dims():
    emb = MockEmbedder(dimensions=768)
    vecs = emb.embed_documents(["pressure drop seal", "inventory bin"])
    assert len(vecs) == 2
    assert len(vecs[0]) == 768
    # L2 ~ 1
    assert abs(sum(x * x for x in vecs[0]) - 1.0) < 1e-5


def test_fit_dims():
    assert len(_fit_dims([1.0, 2.0], 4)) == 4
    assert len(_fit_dims(list(range(10)), 4)) == 4


def test_make_embedder_mock(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("RIPPLEOPS_ENV", "development")
    monkeypatch.delenv("GEMINI_API_KEY", raising=False)
    e = make_embedder()
    assert e.model.startswith("mock")


def test_make_embedder_fail_loud_prod(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "auto")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.delenv("GEMINI_API_KEY", raising=False)
    monkeypatch.delenv("RIPPLEOPS_ALLOW_MOCK_EMBEDDINGS", raising=False)
    try:
        make_embedder()
        raise AssertionError("expected RuntimeError")
    except RuntimeError as e:
        assert "GEMINI_API_KEY" in str(e)


def test_pipeline_posts_batch(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_DIMS", "768")
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "test-svc")

    calls = {}

    def handler(request: httpx.Request) -> httpx.Response:
        calls["url"] = str(request.url)
        calls["headers"] = dict(request.headers)
        body = json.loads(request.content.decode())
        calls["body"] = body
        assert body["chunks"], "expected chunks"
        assert all("embedding" in c for c in body["chunks"])
        assert len(body["chunks"][0]["embedding"]) == 768
        assert request.headers.get("x-rippleops-service-token") == "test-svc"
        return httpx.Response(200, json={"status": "ok"})

    transport = httpx.MockTransport(handler)

    real_client = httpx.Client

    class PatchedClient(httpx.Client):
        def __init__(self, *a, **k):
            k["transport"] = transport
            super().__init__(*a, **k)

    monkeypatch.setattr(httpx, "Client", PatchedClient)
    # pipeline uses httpx.post module-level — patch that too
    def fake_post(url, **kwargs):
        with httpx.Client(transport=transport) as c:
            return c.post(url, **kwargs)

    monkeypatch.setattr(httpx, "post", fake_post)

    result = run_pipeline(corpus_dir=CORPUS, graph_url="http://graph.test", embedder=MockEmbedder(768))
    assert result["status"] == "ok"
    assert result["chunks"] >= 1
    assert result["embedded"] == result["chunks"]
    assert "ingest/batch" in calls["url"]
