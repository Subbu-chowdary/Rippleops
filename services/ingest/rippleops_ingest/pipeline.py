"""Backward-compatible entry: delegates to staged data→llm→ontology→semantics→graph."""

from __future__ import annotations

from pathlib import Path

from rippleops_ingest.embeddings import Embedder
from rippleops_ingest.staged_pipeline import run_staged_pipeline


def run_pipeline(
    corpus_dir: str | Path | None = None,
    graph_url: str | None = None,
    embedder: Embedder | None = None,
) -> dict:
    return run_staged_pipeline(corpus_dir=corpus_dir, graph_url=graph_url, embedder=embedder)
