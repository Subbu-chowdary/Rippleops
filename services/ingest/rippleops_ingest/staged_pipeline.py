"""Staged knowledge pipeline: data → LLM → ontology → semantics → graph."""

from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any, Callable

import httpx

from rippleops_ingest.chunker import chunk_document
from rippleops_ingest.embeddings import Embedder, make_embedder
from rippleops_ingest.llm_extract import llm_extract_chunk
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.ontology import map_ontology
from rippleops_ingest.parse import parse_corpus
from rippleops_ingest.semantics import enrich_semantics

log = get_logger("ingest.staged")

StageCallback = Callable[[str, dict[str, Any]], None]


def _headers() -> dict[str, str]:
    token = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "").strip()
    return {"X-RippleOps-Service-Token": token} if token else {}


def run_staged_pipeline(
    corpus_dir: str | Path | None = None,
    graph_url: str | None = None,
    embedder: Embedder | None = None,
    on_stage: StageCallback | None = None,
) -> dict[str, Any]:
    """Execute the full staged pipeline with optional progress callbacks."""

    def emit(stage: str, detail: dict[str, Any]) -> None:
        log.info("stage", stage=stage, **{k: detail[k] for k in detail if k != "payload"})
        if on_stage:
            on_stage(stage, detail)

    corpus = Path(corpus_dir or os.getenv("RIPPLEOPS_CORPUS_PATH", "./data/corpus"))
    api = (graph_url or os.getenv("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")).rstrip("/")
    embedder = embedder or make_embedder()
    headers = _headers()

    # 1) DATA
    docs = parse_corpus(corpus)
    emit("data", {"files": len(docs)})
    if not docs:
        seed = httpx.post(f"{api}/v1/seed", headers=headers, timeout=30.0)
        seed.raise_for_status()
        emit("graph", {"status": "seeded_demo"})
        return {"status": "seeded_demo", "stages": ["data", "graph"]}

    chunks = []
    for doc in docs:
        chunks.extend(chunk_document(doc))
    emit("data", {"files": len(docs), "chunks": len(chunks)})

    # Embeddings (supporting retrieval; still part of data prep)
    texts = [c.text for c in chunks]
    vectors = embedder.embed_documents(texts) if texts else []
    if len(vectors) != len(chunks):
        raise RuntimeError(f"embed size mismatch: {len(vectors)} vs {len(chunks)}")

    # 2) LLM extract
    entities: dict[str, dict] = {}
    edges: list[dict] = []
    chunk_payload = []
    llm_modes: dict[str, int] = {}
    for chunk, vec in zip(chunks, vectors, strict=True):
        extracted = llm_extract_chunk(chunk.text, chunk.id)
        llm_modes[extracted["mode"]] = llm_modes.get(extracted["mode"], 0) + 1
        for ent in extracted["entities"]:
            entities[ent["id"]] = ent
        edges.extend(extracted["edges"])
        chunk_payload.append(
            {
                "id": chunk.id,
                "doc_id": chunk.doc_id,
                "text": chunk.text,
                "language": chunk.language,
                "page": chunk.page,
                "mentions": extracted.get("mentions") or [],
                "embedding": vec,
            }
        )
        edges.append(
            {
                "id": f"e-{chunk.id}-from",
                "type": "FROM",
                "from": chunk.id,
                "to": chunk.doc_id,
                "properties": {},
            }
        )
    emit("llm", {"chunks": len(chunk_payload), "modes": llm_modes, "entities": len(entities)})

    # 3) ONTOLOGY
    ont = map_ontology(list(entities.values()), edges)
    emit("ontology", {"entities": len(ont["entities"]), "version": ont["ontology_version"]})

    # 4) SEMANTICS
    sem = enrich_semantics(chunk_payload, ont)
    emit("semantics", {"chunks": len(sem["chunks"])})

    # dedupe edges
    seen: set[str] = set()
    uniq_edges = []
    for e in sem["edges"]:
        if e["id"] in seen:
            continue
        seen.add(e["id"])
        uniq_edges.append(e)

    documents = [
        {
            "id": d.doc_id,
            "labels": ["Document"],
            "properties": {
                "title": d.title,
                "language": d.language,
                "source_path": d.source_path,
                "content_type": d.content_type,
                "ontology_primitive": "Source",
            },
        }
        for d in docs
    ]

    payload = {
        "documents": documents,
        "chunks": sem["chunks"],
        "entities": sem["entities"],
        "edges": uniq_edges,
    }

    # 5) GRAPH
    r = httpx.post(f"{api}/v1/ingest/batch", json=payload, headers=headers, timeout=120.0)
    r.raise_for_status()
    result = {
        "status": "ok",
        "pipeline": "data→llm→ontology→semantics→graph",
        "files": len(docs),
        "chunks": len(sem["chunks"]),
        "embedded": len(vectors),
        "entities": len(sem["entities"]),
        "edges": len(uniq_edges),
        "embed_model": embedder.model,
        "llm_modes": llm_modes,
        "ontology_version": ont["ontology_version"],
    }
    emit("graph", {k: result[k] for k in result if k != "pipeline"})
    return result


def notify_auth_job(job_id: str, status: str, stage: str, detail: dict[str, Any]) -> None:
    auth = os.getenv("AUTH_SERVICE_URL", "http://127.0.0.1:8085").rstrip("/")
    headers = _headers()
    headers["Content-Type"] = "application/json"
    try:
        httpx.patch(
            f"{auth}/v1/admin/ingest-jobs/{job_id}",
            headers=headers,
            content=json.dumps({"status": status, "stage": stage, "detail": detail}),
            timeout=15.0,
        )
    except Exception as e:  # noqa: BLE001
        log.warning("auth_job_notify_failed", error=str(e), job_id=job_id)
