"""Independent stage worker: claim → process → complete/fail (DLQ on max attempts).

Run: python -m rippleops_ingest.stage_worker --stage connector-fetch --once
"""

from __future__ import annotations

import argparse
import os
import time
from typing import Any, Callable

from rippleops_ingest.control_plane import (
    STAGE_CHUNK,
    STAGE_EMBED,
    STAGE_EXTRACT,
    STAGE_FETCH,
    STAGE_GRAPH_WRITE,
    STAGE_PARSE,
    STAGE_VALIDATE,
    idempotency_key,
)
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.stage_queue import claim, complete, enqueue, fail
from rippleops_ingest.tenant_context import STORE_KEY, key_belongs_to_org

log = get_logger("ingest.stage_worker")

Handler = Callable[[dict[str, Any]], dict[str, Any]]

# Default stage chain after fetch (sync may already have ingested inline).
_NEXT = {
    STAGE_FETCH: STAGE_PARSE,
    STAGE_PARSE: STAGE_CHUNK,
    STAGE_CHUNK: STAGE_EMBED,
    STAGE_EMBED: STAGE_EXTRACT,
    STAGE_EXTRACT: STAGE_VALIDATE,
    STAGE_VALIDATE: STAGE_GRAPH_WRITE,
}


def _job_store_key(run: dict[str, Any]) -> str | None:
    """The graph a queued run was created for, or None for runs queued before graphs were recorded (default graph).

    The key must be one of the run's own organisation's stores. A run that names anyone else's store is refused before
    any handler runs, so nothing can be written there, whatever the payload says.
    """
    key = str(_payload(run).get("store_key") or "").strip()
    if not key:
        return None
    org = str(run.get("org_id") or "").strip()
    if not key_belongs_to_org(key, org):
        raise ValueError("this job targets a graph outside its organisation")
    return key


def _payload(run: dict[str, Any]) -> dict[str, Any]:
    p = run.get("payload")
    return p if isinstance(p, dict) else {}


def _handle_fetch(run: dict[str, Any]) -> dict[str, Any]:
    payload = _payload(run)
    # Inline sync already fetched; queue item enables resume / reprocess.
    return {"acked": True, "external_id": run.get("external_id"), "provider": payload.get("provider")}


def _handle_parse(run: dict[str, Any]) -> dict[str, Any]:
    payload = _payload(run)
    text = str(payload.get("text") or "")
    if text:
        # Structure preserved as canonical blocks for downstream chunking.
        blocks = [{"type": "paragraph", "text": text}]
        payload = {**payload, "blocks": blocks, "parsed": True}
        _enqueue_next(run, STAGE_PARSE, payload)
        return {"parsed": True, "blocks": len(blocks)}
    _enqueue_next(run, STAGE_PARSE, payload)
    return {"parsed": True, "note": "no text in payload; chain continues"}


def _handle_chunk(run: dict[str, Any]) -> dict[str, Any]:
    from rippleops_ingest.chunker import chunk_document
    from rippleops_ingest.parse import ParsedDoc

    payload = _payload(run)
    text = str(payload.get("text") or "")
    doc_id = str(payload.get("doc_id") or run.get("external_id") or "doc-unknown")
    n = 0
    if text:
        doc = ParsedDoc(
            doc_id=doc_id,
            title=str(payload.get("title") or doc_id),
            text=text,
            language=str(payload.get("language") or "en"),
            source_path=str(payload.get("uri") or ""),
            content_type="txt",
        )
        chunks = chunk_document(doc)
        n = len(chunks)
        payload = {
            **payload,
            "chunk_ids": [c.id for c in chunks],
            "chunk_texts": [c.text for c in chunks],
        }
    _enqueue_next(run, STAGE_CHUNK, payload)
    return {"chunks": n}


def _handle_embed(run: dict[str, Any]) -> dict[str, Any]:
    from rippleops_ingest.embeddings import make_embedder

    payload = _payload(run)
    texts = payload.get("chunk_texts") or []
    if isinstance(texts, list) and texts:
        emb = make_embedder()
        vectors = emb.embed_documents([str(t) for t in texts])
        payload = {**payload, "embeddings": len(vectors), "embed_model": emb.model}
    _enqueue_next(run, STAGE_EMBED, payload)
    return {"embedded": len(texts) if isinstance(texts, list) else 0}


def _handle_extract(run: dict[str, Any]) -> dict[str, Any]:
    from rippleops_ingest.claims import extract_claims

    payload = _payload(run)
    texts = payload.get("chunk_texts") or []
    claim_count = 0
    if isinstance(texts, list):
        for i, t in enumerate(texts):
            items = extract_claims(str(t), f"chunk-{i}", doc_id=str(payload.get("doc_id") or ""))
            claim_count += len(items)
    _enqueue_next(run, STAGE_EXTRACT, {**payload, "claims_found": claim_count})
    return {"claims": claim_count}


def _handle_validate(run: dict[str, Any]) -> dict[str, Any]:
    payload = _payload(run)
    ok = bool(payload.get("external_id") or payload.get("doc_id") or run.get("external_id"))
    if not ok:
        raise ValueError("validation failed: missing identity")
    _enqueue_next(run, STAGE_VALIDATE, payload)
    return {"validated": True}


def _handle_graph_write(run: dict[str, Any]) -> dict[str, Any]:
    """Final stage: if payload has text, ingest; else mark complete (already written inline)."""
    payload = _payload(run)
    text = str(payload.get("text") or "").strip()
    connector_id = str(run.get("connector_id") or payload.get("connector_id") or "")
    org_id = str(run.get("org_id") or "")
    if text and connector_id:
        from rippleops_ingest.document_ingest import ingest_text_document

        # The target graph was bound for this run in process_once (from the key recorded when it was queued).
        result = ingest_text_document(
            connector_id=connector_id,
            title=str(payload.get("title") or run.get("external_id") or "queued-doc"),
            text=text,
            metadata={
                "external_id": run.get("external_id"),
                "source_version": run.get("source_version"),
                "source": "stage_queue",
                "principals": payload.get("principals") or ["*"],
            },
            org_id=org_id or None,
            stage=True,
        )
        return {"written": True, "chunks": result.get("chunks"), "doc_id": result.get("doc_id")}
    return {"written": False, "note": "already ingested inline or empty payload"}


def _enqueue_next(run: dict[str, Any], current: str, payload: dict[str, Any]) -> None:
    nxt = _NEXT.get(current)
    if not nxt:
        return
    org = str(run.get("org_id") or "")
    job = str(run.get("job_id") or "")
    connector = str(run.get("connector_id") or "")
    ext = str(run.get("external_id") or "")
    ver = str(run.get("source_version") or "1")
    if not org or not job:
        return
    enqueue(
        job_id=job,
        org_id=org,
        stage=nxt,
        idempotency_key=idempotency_key(org, connector, ext, ver, nxt),
        connector_id=connector,
        external_id=ext,
        source_version=ver,
        next_stage=_NEXT.get(nxt, ""),
        payload=payload,
    )


HANDLERS: dict[str, Handler] = {
    STAGE_FETCH: _handle_fetch,
    STAGE_PARSE: _handle_parse,
    STAGE_CHUNK: _handle_chunk,
    STAGE_EMBED: _handle_embed,
    STAGE_EXTRACT: _handle_extract,
    STAGE_VALIDATE: _handle_validate,
    STAGE_GRAPH_WRITE: _handle_graph_write,
}


def process_once(stage: str, *, owner: str = "ingest-worker", limit: int = 5) -> int:
    runs = claim(stage, owner=owner, limit=limit)
    processed = 0
    handler = HANDLERS.get(stage)
    for run in runs:
        rid = int(run.get("id") or 0)
        if not rid:
            continue
        token = None
        try:
            # Bind this run's graph for the handler and for the next stage it queues, and always release it, so one
            # run's graph can never leak into the next run handled by the same process.
            token = STORE_KEY.set(_job_store_key(run))
            if handler is None:
                complete(rid, {"skipped": True, "reason": f"no handler for {stage}"})
            else:
                detail = handler(run)
                complete(rid, detail)
            processed += 1
        except Exception as e:  # noqa: BLE001
            log.warning("stage_handler_failed", stage=stage, id=rid, error=str(e))
            fail(rid, str(e), detail={"stage": stage})
        finally:
            if token is not None:
                STORE_KEY.reset(token)
    return processed


def run_loop(stage: str, *, poll_seconds: float = 2.0, owner: str = "ingest-worker") -> None:
    log.info("stage_worker_start", stage=stage, owner=owner)
    while True:
        n = process_once(stage, owner=owner)
        if n == 0:
            time.sleep(poll_seconds)


def main() -> None:
    p = argparse.ArgumentParser(description="RippleOps durable stage worker")
    p.add_argument("--stage", default=os.getenv("RIPPLEOPS_STAGE", STAGE_FETCH))
    p.add_argument("--once", action="store_true")
    p.add_argument("--owner", default=os.getenv("RIPPLEOPS_WORKER_OWNER", "ingest-worker"))
    p.add_argument("--poll", type=float, default=float(os.getenv("RIPPLEOPS_STAGE_POLL", "2")))
    args = p.parse_args()
    if args.once:
        n = process_once(args.stage, owner=args.owner)
        print(f"processed={n}")
        return
    run_loop(args.stage, poll_seconds=args.poll, owner=args.owner)


if __name__ == "__main__":
    main()
