"""HTTP worker service + CLI ingest entrypoint (+ Temporal when configured)."""

from __future__ import annotations

import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from rippleops_ingest.logging_setup import configure_logging, get_logger
from rippleops_ingest.staged_pipeline import notify_auth_job, run_staged_pipeline

configure_logging()
log = get_logger("ingest")


def run_ingest(corpus_dir: str | None = None, job_id: str | None = None) -> dict:
    def on_stage(stage: str, detail: dict) -> None:
        if job_id:
            status = "completed" if stage == "graph" else "running"
            notify_auth_job(job_id, status, stage, detail)

    return run_staged_pipeline(corpus_dir=corpus_dir, on_stage=on_stage if job_id else None)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt: str, *args) -> None:
        log.debug("http", msg=fmt % args)

    def _json(self, code: int, body: dict) -> None:
        data = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _read_json(self) -> dict:
        length = int(self.headers.get("Content-Length") or 0)
        if length <= 0:
            return {}
        return json.loads(self.rfile.read(length) or b"{}")

    def do_GET(self) -> None:  # noqa: N802
        if self.path.startswith("/healthz"):
            from rippleops_ingest.temporal_workflow import temporal_enabled

            self._json(
                200,
                {
                    "status": "ok",
                    "service": "ingest",
                    "pipeline": "data→llm→ontology→semantics→graph",
                    "temporal": temporal_enabled(),
                },
            )
            return
        self._json(404, {"error": "not found"})

    def do_POST(self) -> None:  # noqa: N802
        if self.path.startswith("/v1/workers/run") or self.path.startswith("/v1/run"):
            try:
                body = self._read_json()
                job_id = body.get("job_id")
                use_temporal = body.get("temporal")
                from rippleops_ingest.temporal_workflow import start_workflow, temporal_enabled

                if (use_temporal or temporal_enabled()) and temporal_enabled() and job_id:
                    import asyncio

                    wf_id = asyncio.run(start_workflow(job_id))
                    notify_auth_job(job_id, "queued", "queued", {"workflow_id": wf_id})
                    self._json(202, {"status": "accepted", "workflow_id": wf_id, "job_id": job_id})
                    return

                result = run_ingest(job_id=job_id)
                self._json(200, result)
            except Exception as e:  # noqa: BLE001
                log.exception("ingest_failed")
                self._json(500, {"error": str(e)})
            return
        self._json(404, {"error": "not found"})


def serve() -> None:
    addr = os.getenv("INGEST_HTTP_ADDR", "0.0.0.0:8084")
    host, port_s = addr.rsplit(":", 1)
    port = int(port_s)
    server = ThreadingHTTPServer((host if host != "0.0.0.0" else "", port), Handler)
    log.info("ingest-service listening", addr=addr)
    server.serve_forever()


def serve_temporal_worker() -> None:
    import asyncio

    from rippleops_ingest.temporal_workflow import start_worker

    log.info("temporal_worker_starting")
    asyncio.run(start_worker())


if __name__ == "__main__":
    mode = os.getenv("INGEST_MODE", "serve")
    if mode == "once":
        print(json.dumps(run_ingest()))
    elif mode == "temporal_worker":
        serve_temporal_worker()
    else:
        serve()
