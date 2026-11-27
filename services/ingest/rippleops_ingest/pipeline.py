"""Full ingest pipeline: parse → chunk → embed → extract → graph batch write."""

from __future__ import annotations

import os
from pathlib import Path

import httpx

from rippleops_ingest.chunker import chunk_document
from rippleops_ingest.embeddings import Embedder, make_embedder
from rippleops_ingest.extract import extract_from_text
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.parse import parse_corpus

log = get_logger("ingest.pipeline")


def _service_headers() -> dict[str, str]:
    token = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "").strip()
    if not token:
        return {}
    return {"X-RippleOps-Service-Token": token}


def run_pipeline(
    corpus_dir: str | Path | None = None,
    graph_url: str | None = None,
    embedder: Embedder | None = None,
) -> dict:
    corpus = Path(corpus_dir or os.getenv("RIPPLEOPS_CORPUS_PATH", "./data/corpus"))
    api = (graph_url or os.getenv("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")).rstrip("/")
    embedder = embedder or make_embedder()
    headers = _service_headers()

    log.info(
        "pipeline_start",
        corpus=str(corpus),
        graph_url=api,
        embed_model=embedder.model,
        dims=embedder.dimensions,
    )

    docs = parse_corpus(corpus)
    if not docs:
        log.warning("corpus_empty_seeding_demo")
        seed = httpx.post(f"{api}/v1/seed", headers=headers, timeout=30.0)
        seed.raise_for_status()
        return {"status": "seeded_demo", "files": 0, "chunks": 0, "embedded": 0}

    all_chunks = []
    for doc in docs:
        all_chunks.extend(chunk_document(doc))

    texts = [c.text for c in all_chunks]
    vectors = embedder.embed_documents(texts) if texts else []
    if len(vectors) != len(all_chunks):
        raise RuntimeError(f"embed size mismatch: {len(vectors)} vs {len(all_chunks)}")

    documents = []
    entities: dict[str, dict] = {}
    edge_list: list[dict] = []
    chunk_payload = []

    for doc in docs:
        documents.append(
            {
                "id": doc.doc_id,
                "labels": ["Document"],
                "properties": {
                    "title": doc.title,
                    "language": doc.language,
                    "source_path": doc.source_path,
                    "content_type": doc.content_type,
                },
            }
        )

    for chunk, vec in zip(all_chunks, vectors, strict=True):
        ex = extract_from_text(chunk.text, chunk.id)
        for ent in ex.entities:
            entities[ent["id"]] = ent
        edge_list.extend(ex.edges)
        chunk_payload.append(
            {
                "id": chunk.id,
                "doc_id": chunk.doc_id,
                "text": chunk.text,
                "language": chunk.language,
                "page": chunk.page,
                "mentions": ex.mentions,
                "embedding": vec,
            }
        )
        # provenance edge chunk -> document
        edge_list.append(
            {
                "id": f"e-{chunk.id}-from",
                "type": "FROM",
                "from": chunk.id,
                "to": chunk.doc_id,
                "properties": {},
            }
        )

    # dedupe edges by id
    seen_e: set[str] = set()
    uniq_edges = []
    for e in edge_list:
        if e["id"] in seen_e:
            continue
        seen_e.add(e["id"])
        uniq_edges.append(e)

    payload = {
        "documents": documents,
        "chunks": chunk_payload,
        "entities": list(entities.values()),
        "edges": uniq_edges,
    }

    r = httpx.post(f"{api}/v1/ingest/batch", json=payload, headers=headers, timeout=120.0)
    r.raise_for_status()

    result = {
        "status": "ok",
        "files": len(docs),
        "chunks": len(chunk_payload),
        "embedded": len(vectors),
        "entities": len(entities),
        "edges": len(uniq_edges),
        "embed_model": embedder.model,
        "embed_dims": embedder.dimensions,
    }
    log.info("pipeline_complete", **result)
    return result
