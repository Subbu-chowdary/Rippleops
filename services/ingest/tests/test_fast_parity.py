"""Pure-Python hash embed stays available; Rust is optional acceleration."""

from rippleops_ingest.embeddings import MockEmbedder, _hash_embed


def test_mock_embedder_without_fast(monkeypatch):
    monkeypatch.delenv("RIPPLEOPS_FAST_URL", raising=False)
    emb = MockEmbedder(32)
    vecs = emb.embed_documents(["pressure drop seal"])
    assert len(vecs) == 1
    assert len(vecs[0]) == 32
    assert abs(sum(x * x for x in vecs[0]) ** 0.5 - 1.0) < 1e-4
    assert vecs[0] == _hash_embed("pressure drop seal", 32)
