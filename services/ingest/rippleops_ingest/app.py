"""HTTP worker service + CLI ingest entrypoint (+ Temporal when configured)."""

from __future__ import annotations

import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from rippleops_ingest.logging_setup import configure_logging, get_logger
from rippleops_ingest.staged_pipeline import notify_auth_job, run_staged_pipeline

configure_logging()
log = get_logger("ingest")


def run_ingest(
    corpus_dir: str | None = None,
    job_id: str | None = None,
    org_id: str | None = None,
) -> dict:
    def on_stage(stage: str, detail: dict) -> None:
        if job_id:
            status = "completed" if stage == "graph" else "running"
            notify_auth_job(job_id, status, stage, detail)

    return run_staged_pipeline(
        corpus_dir=corpus_dir,
        on_stage=on_stage if job_id else None,
        org_id=org_id,
    )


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

    def _org_id(self, body: dict | None = None) -> str | None:
        # Header always wins — body org_id cannot override an authenticated tenant header.
        h = (self.headers.get("X-RippleOps-Org") or "").strip()
        if h:
            return h
        if body and body.get("org_id"):
            return str(body["org_id"]).strip() or None
        return (os.getenv("RIPPLEOPS_ORG_ID") or "").strip() or None

    def _authorized(self) -> bool:
        expected = (os.getenv("RIPPLEOPS_SERVICE_TOKEN") or "").strip()
        if not expected:
            env = (os.getenv("RIPPLEOPS_ENV") or "").strip().lower()
            if env in ("development", "dev", "test"):
                return True
            self._json(503, {"error": "RIPPLEOPS_SERVICE_TOKEN not configured"})
            return False
        got = (self.headers.get("X-RippleOps-Service-Token") or "").strip()
        if got != expected:
            self._json(401, {"error": "unauthorized"})
            return False
        return True

    def do_GET(self) -> None:  # noqa: N802
        path = self.path.split("?", 1)[0]
        if path.startswith("/healthz"):
            from rippleops_ingest.temporal_workflow import temporal_enabled

            self._json(
                200,
                {
                    "status": "ok",
                    "service": "ingest",
                    "pipeline": "data→llm→ontology→semantics→graph",
                    "temporal": temporal_enabled(),
                    "mcp_ingest": True,
                },
            )
            return
        if path.startswith("/v1/connectors"):
            if not self._authorized():
                return
            from rippleops_ingest.connectors import list_connectors

            org = self._org_id(None)
            self._json(200, {"connectors": list_connectors(org), "org_id": org})
            return
        self._json(404, {"error": "not found"})

    def do_POST(self) -> None:  # noqa: N802
        path = self.path.split("?", 1)[0]
        if path.startswith("/v1/workers/run") or path.startswith("/v1/run"):
            if not self._authorized():
                return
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

                result = run_ingest(job_id=job_id, org_id=self._org_id(body))
                self._json(200, result)
            except Exception as e:  # noqa: BLE001
                log.exception("ingest_failed")
                self._json(500, {"error": str(e)})
            return

        if path.rstrip("/") == "/v1/connectors":
            if not self._authorized():
                return
            try:
                body = self._read_json()
                from rippleops_ingest.connectors import register_connector

                org = self._org_id(body)
                conn = register_connector(
                    app_id=str(body.get("app_id") or body.get("id") or ""),
                    name=str(body.get("name") or body.get("app_id") or ""),
                    kind=str(body.get("kind") or "custom"),
                    description=str(body.get("description") or ""),
                    metadata=body.get("metadata") if isinstance(body.get("metadata"), dict) else None,
                    org_id=org,
                )
                self._json(200, {"status": "ok", "connector": conn, "org_id": org})
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("connector_register_failed")
                self._json(500, {"error": str(e)})
            return

        if path.startswith("/v1/connectors/documents") or path.startswith("/v1/mcp/ingest"):
            if not self._authorized():
                return
            try:
                body = self._read_json()
                from rippleops_ingest.connectors import bump_docs, get_connector, register_connector
                from rippleops_ingest.document_ingest import ingest_text_document

                org = self._org_id(body)
                connector_id = str(body.get("connector_id") or body.get("app_id") or "custom")
                if not get_connector(connector_id, org):
                    register_connector(app_id=connector_id, name=connector_id, kind="custom", org_id=org)
                result = ingest_text_document(
                    connector_id=connector_id,
                    title=str(body.get("title") or "Untitled"),
                    text=str(body.get("text") or ""),
                    language=str(body.get("language") or "en"),
                    content_type=str(body.get("content_type") or "txt"),
                    doc_id=body.get("doc_id"),
                    metadata=body.get("metadata") if isinstance(body.get("metadata"), dict) else None,
                    stage=bool(body.get("stage", True)),
                    org_id=org,
                )
                bump_docs(connector_id, 1, org_id=org)
                self._json(200, result)
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("connector_ingest_failed")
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
