"""Staged knowledge pipeline: data → LLM → ontology → semantics → graph."""

from __future__ import annotations

import json
import os
from contextvars import ContextVar
from pathlib import Path
from typing import Any, Callable

import httpx

from rippleops_ingest.chunker import chunk_document
from rippleops_ingest.embeddings import Embedder, make_embedder
from rippleops_ingest.llm_extract import llm_extract_chunk
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.ontology import map_ontology
from rippleops_ingest.parse import parse_corpus
from rippleops_ingest.relevance import filter_batch
from rippleops_ingest.semantics import enrich_semantics

log = get_logger("ingest.staged")

StageCallback = Callable[[str, dict[str, Any]], None]


# Which graph of the organisation this request writes to. The gateway has already checked that the signed-in user may
# write to it and sends the graph's store key; this carries it to the graph service without threading a new argument
# through every function. It is per request (and per queued stage run), never global.
STORE_KEY: ContextVar[str | None] = ContextVar("rippleops_store_key", default=None)


def _headers(org_id: str | None = None) -> dict[str, str]:
    h: dict[str, str] = {}
    token = os.getenv("RIPPLEOPS_SERVICE_TOKEN", "").strip()
    if token:
        h["X-RippleOps-Service-Token"] = token
    org = (org_id or os.getenv("RIPPLEOPS_ORG_ID", "")).strip()
    if org:
        h["X-RippleOps-Org"] = org
    store_key = (STORE_KEY.get() or "").strip()
    if store_key:
        h["X-RippleOps-Store-Key"] = store_key
    return h


def run_staged_pipeline(
    corpus_dir: str | Path | None = None,
    graph_url: str | None = None,
    embedder: Embedder | None = None,
    on_stage: StageCallback | None = None,
    org_id: str | None = None,
) -> dict[str, Any]:
    """Execute the full staged pipeline with optional progress callbacks."""

    def emit(stage: str, detail: dict[str, Any]) -> None:
        log.info("stage", stage=stage, **{k: detail[k] for k in detail if k != "payload"})
        if on_stage:
            on_stage(stage, detail)

    org = (org_id or os.getenv("RIPPLEOPS_ORG_ID", "")).strip() or None
    default_corpus = "./data/corpus"
    if org:
        default_corpus = f"./data/corpus/{org}"
    corpus = Path(corpus_dir or os.getenv("RIPPLEOPS_CORPUS_PATH", default_corpus))
    api = (graph_url or os.getenv("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")).rstrip("/")
    embedder = embedder or make_embedder()
    headers = _headers(org)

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

    chunks_t2, ents_t2, edges_t2, rel_stats = filter_batch(sem["chunks"], sem["entities"], uniq_edges)
    emit("relevance", rel_stats)
    payload = {
        "documents": documents,
        "chunks": chunks_t2,
        "entities": ents_t2,
        "edges": edges_t2,
    }

    # 5) GRAPH — chunked batches with retries (all-or-nothing per sub-batch)
    batches_sent = _post_ingest_chunked(api, payload, headers)
    result = {
        "status": "ok",
        "pipeline": "data→llm→ontology→semantics→relevance→graph",
        "org_id": org,
        "files": len(docs),
        "chunks": len(chunks_t2),
        "embedded": len(chunks_t2),  # post-T2; only survivors land in Relate
        "entities": len(ents_t2),
        "edges": len(edges_t2),
        "relevance": rel_stats,
        "embed_model": embedder.model,
        "llm_modes": llm_modes,
        "ontology_version": ont["ontology_version"],
        "batches_sent": batches_sent,
    }
    emit("graph", {k: result[k] for k in result if k != "pipeline"})
    return result


def _post_ingest_chunked(api: str, payload: dict[str, Any], headers: dict[str, str]) -> int:
    chunk_size = max(1, int(os.getenv("RIPPLEOPS_INGEST_BATCH_SIZE", "40")))
    retries = max(1, int(os.getenv("RIPPLEOPS_INGEST_RETRIES", "3")))
    chunks = payload.get("chunks") or []
    entities = payload.get("entities") or []
    documents = payload.get("documents") or []
    edges = payload.get("edges") or []

    if not chunks:
        _post_with_retries(
            f"{api}/v1/ingest/batch",
            {"documents": documents, "chunks": [], "entities": entities, "edges": edges},
            headers,
            retries,
        )
        return 1

    sent = 0
    for i in range(0, len(chunks), chunk_size):
        part_chunks = chunks[i : i + chunk_size]
        # First batch carries documents/entities; later batches carry only chunks + related edges.
        if i == 0:
            body = {
                "documents": documents,
                "chunks": part_chunks,
                "entities": entities,
                "edges": edges,
            }
        else:
            ids = {c["id"] for c in part_chunks}
            body = {
                "documents": [],
                "chunks": part_chunks,
                "entities": [],
                "edges": [e for e in edges if e.get("from") in ids or e.get("to") in ids],
            }
        _post_with_retries(f"{api}/v1/ingest/batch", body, headers, retries)
        sent += 1
    return sent


def _post_with_retries(url: str, body: dict[str, Any], headers: dict[str, str], retries: int) -> None:
    last_err: Exception | None = None
    for attempt in range(1, retries + 1):
        try:
            r = httpx.post(url, json=body, headers=headers, timeout=120.0)
            r.raise_for_status()
            return
        except Exception as e:  # noqa: BLE001
            last_err = e
            log.warning("ingest_batch_retry", attempt=attempt, retries=retries, error=str(e))
    assert last_err is not None
    raise last_err


# Map legacy pipeline stage names → ADR-010 durable stage queue names.
_STAGE_MAP = {
    "queued": "connector-discovery",
    "data": "document-parse",
    "llm": "knowledge-extract",
    "ontology": "entity-resolve",
    "semantics": "knowledge-validate",
    "relevance": "knowledge-validate",
    "graph": "graph-write",
}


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

    # Durable per-stage run (ADR-010); best-effort.
    org = (os.getenv("RIPPLEOPS_ORG_ID") or "").strip()
    if not org or not job_id:
        return
    from rippleops_ingest.control_plane import idempotency_key, record_stage_run

    adr_stage = _STAGE_MAP.get(stage, stage)
    run_status = status if status in ("queued", "running", "completed", "failed", "dead_letter", "skipped") else "running"
    if status == "completed" and stage == "graph":
        run_status = "completed"
    elif status in ("failed", "error"):
        run_status = "failed"
    elif status == "running":
        run_status = "running"
    record_stage_run(
        job_id=job_id,
        org_id=org,
        stage=adr_stage,
        status=run_status,
        idempotency_key=idempotency_key(org, "pipeline", job_id, stage, adr_stage),
        detail=detail if isinstance(detail, dict) else {},
        error=str(detail.get("error")) if isinstance(detail, dict) and detail.get("error") else None,
    )
