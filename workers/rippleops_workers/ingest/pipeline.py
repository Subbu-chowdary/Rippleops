"""Ingestion pipeline: corpus → chunk → embed → validated write batches via Go API.

Workers never open the Relate store for writing (ADR-001).
"""

from __future__ import annotations

import os
from pathlib import Path

from opentelemetry import trace

from rippleops_workers.logging.setup import get_logger

log = get_logger("rippleops.ingest")
tracer = trace.get_tracer("rippleops.ingest")


def run_ingest(corpus_dir: str | Path | None = None) -> dict:
    corpus = Path(corpus_dir or os.getenv("RIPPLEOPS_CORPUS_PATH", "./data/corpus"))
    api = os.getenv("RIPPLEOPS_API_BASE", "http://localhost:8080")

    with tracer.start_as_current_span("ingest.run") as span:
        span.set_attribute("ingest.corpus_dir", str(corpus))
        span.set_attribute("ingest.api_base", api)
        log.info("ingest_start", corpus_dir=str(corpus), api_base=api)

        files = list(corpus.glob("**/*")) if corpus.exists() else []
        log.info("ingest_scan", file_count=len(files))

        # TODO: parse → chunk → Gemini Embedding 2 → entity extract → POST /v1/ingest/batch
        result = {
            "status": "stub",
            "files_seen": len(files),
            "note": "workers submit batches to Go; Go owns Relate writes",
        }
        log.info("ingest_complete", **result)
        return result


if __name__ == "__main__":
    from rippleops_workers.logging.setup import configure_logging

    configure_logging()
    run_ingest()
