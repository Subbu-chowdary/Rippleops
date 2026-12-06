"""Local embeddings: no language model or API; padded to the store size; served to the graph for questions."""

import json
import math
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from threading import Thread

import pytest

from rippleops_ingest import embeddings
from rippleops_ingest.embeddings import LocalEmbedder, make_embedder


class _FakeEngine:
    def embed(self, texts):
        for t in texts:
            yield [float(len(t)), 1.0, 0.0, 2.0]


@pytest.fixture
def fake_model(monkeypatch):
    monkeypatch.setitem(LocalEmbedder._models, "fake-model", _FakeEngine())
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "local")
    monkeypatch.setenv("RIPPLEOPS_LOCAL_EMBED_MODEL", "fake-model")
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_DIMS", "8")


def test_local_mode_pads_to_the_store_size_without_changing_similarity(fake_model):
    emb = make_embedder()
    assert isinstance(emb, LocalEmbedder) and emb.model == "local:fake-model" and emb.dimensions == 8
    a, b = emb.embed_documents(["seal", "bearing noise"])
    assert len(a) == len(b) == 8 and a[4:] == [0.0] * 4
    assert math.isclose(sum(x * x for x in a), 1.0, rel_tol=1e-6)

    def cos(u, v):
        return sum(x * y for x, y in zip(u, v, strict=True))

    raw = [list(_FakeEngine().embed(["seal"]))[0], list(_FakeEngine().embed(["bearing noise"]))[0]]
    raw = [embeddings._l2_normalize(v) for v in raw]
    assert math.isclose(cos(a, b), cos(raw[0], raw[1]), rel_tol=1e-9), "padding with zeros keeps cosine the same"


def test_a_model_larger_than_the_store_is_refused(monkeypatch):
    monkeypatch.setitem(LocalEmbedder._models, "wide", _FakeEngine())
    with pytest.raises(RuntimeError, match="RIPPLEOPS_EMBEDDING_DIMS"):
        LocalEmbedder("wide", dimensions=2).embed_documents(["x"])


def test_the_embed_endpoint_needs_the_service_token(fake_model, monkeypatch, tmp_path):
    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path))
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def post(body, token=None):
        conn = HTTPConnection(host, port, timeout=5)
        raw = json.dumps(body).encode()
        headers = {"Content-Type": "application/json", "Content-Length": str(len(raw))}
        if token:
            headers["X-RippleOps-Service-Token"] = token
        conn.request("POST", "/v1/embed", body=raw, headers=headers)
        r = conn.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        conn.close()
        return out

    try:
        assert post({"texts": ["seal"]})[0] == 401
        status, body = post({"texts": ["seal", "pump"], "kind": "query"}, "svc")
        assert status == 200 and len(body["vectors"]) == 2 and body["dims"] == 8 and body["model"] == "local:fake-model"
        assert post({"texts": []}, "svc")[0] == 400
        assert post({"texts": ["x"] * 65}, "svc")[0] == 400
    finally:
        server.shutdown()


def _model_cached() -> bool:
    try:
        from fastembed import TextEmbedding  # noqa: F401
    except ImportError:
        return False
    import os
    import tempfile
    from pathlib import Path

    root = Path(os.getenv("FASTEMBED_CACHE_PATH") or Path(tempfile.gettempdir()) / "fastembed_cache")
    return root.exists() and any("MiniLM" in p.name for p in root.iterdir())


@pytest.mark.skipif(not _model_cached(), reason="fastembed or its model is not installed here; tests never download")
def test_the_real_model_ranks_meaning_over_words():
    emb = LocalEmbedder(dimensions=768)
    q, near, far = emb.embed_documents(["the pump is making a grinding sound", "bearing noise on the drive end", "canteen menu for Monday"])

    def cos(u, v):
        return sum(x * y for x, y in zip(u, v, strict=True))

    assert cos(q, near) > cos(q, far)
