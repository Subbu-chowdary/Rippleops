"""HTTP worker service + CLI ingest entrypoint."""

from __future__ import annotations

import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from rippleops_ingest.logging_setup import configure_logging, get_logger
from rippleops_ingest.pipeline import run_pipeline

configure_logging()
log = get_logger("ingest")


def run_ingest(corpus_dir: str | None = None) -> dict:
    return run_pipeline(corpus_dir=corpus_dir)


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

    def do_GET(self) -> None:  # noqa: N802
        if self.path.startswith("/healthz"):
            self._json(
                200,
                {
                    "status": "ok",
                    "service": "ingest",
                    "pipeline": "parse→chunk→embed→extract→graph",
                },
            )
            return
        self._json(404, {"error": "not found"})

    def do_POST(self) -> None:  # noqa: N802
        if self.path.startswith("/v1/workers/run") or self.path.startswith("/v1/run"):
            try:
                result = run_ingest()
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


if __name__ == "__main__":
    mode = os.getenv("INGEST_MODE", "serve")
    if mode == "once":
        print(json.dumps(run_ingest()))
    else:
        serve()
