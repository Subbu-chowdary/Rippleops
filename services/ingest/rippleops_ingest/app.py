"""HTTP worker service + CLI ingest entrypoint (+ Temporal when configured)."""

from __future__ import annotations

import json
import os
import re
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from rippleops_ingest.logging_setup import configure_logging, get_logger
from rippleops_ingest.staged_pipeline import STORE_KEY, notify_auth_job, run_staged_pipeline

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

    def _bind_tenant(self) -> None:
        """Write to the graph the gateway selected for this request (its store key), or the organisation's own."""
        STORE_KEY.set((self.headers.get("X-RippleOps-Store-Key") or "").strip() or None)

    def do_GET(self) -> None:  # noqa: N802
        self._bind_tenant()
        path = self.path.split("?", 1)[0]
        if path.rstrip("/") == "/v1/semantics":
            if not self._authorized():
                return
            from rippleops_ingest import semantics_config as sc
            from rippleops_ingest.rules_extract import builtin_reference

            self._json(200, {"config": sc.load(self._org_id()).to_json(), "builtin": builtin_reference(), "limits": {"entities": sc.MAX_ENTITIES, "prefixes": sc.MAX_PREFIXES}})
            return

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
                    "mcp_outbound": True,
                },
            )
            return
        if not self._authorized() and path.startswith("/v1/"):
            return
        if path.rstrip("/") == "/v1/connectors/catalog":
            from rippleops_ingest.connectors import catalog_templates

            self._json(200, {"catalog": catalog_templates()})
            return
        if path.rstrip("/") == "/v1/connectors":
            from rippleops_ingest.connectors import list_connectors, redact_secrets, with_schedule

            org = self._org_id(None)
            self._json(200, redact_secrets({"connectors": [with_schedule(c) for c in list_connectors(org)], "org_id": org}))
            return
        m = re.fullmatch(r"/v1/connectors/([^/]+)", path)
        if m and m.group(1) not in ("catalog", "documents"):
            from rippleops_ingest.connectors import get_connector, redact_secrets, with_schedule

            org = self._org_id(None)
            conn = get_connector(m.group(1), org)
            if not conn:
                self._json(404, {"error": "not found"})
                return
            self._json(200, redact_secrets({"connector": with_schedule(conn), "org_id": org}))
            return
        self._json(404, {"error": "not found"})

    def do_DELETE(self) -> None:  # noqa: N802
        """Disconnect a source: its settings and sign-in details are removed. What it already taught the graph stays."""
        self._bind_tenant()
        path = self.path.split("?", 1)[0]
        m = re.fullmatch(r"/v1/connectors/([^/]+)", path)
        if not m or m.group(1) in ("catalog", "documents"):
            self._json(404, {"error": "not found"})
            return
        if not self._authorized():
            return
        from rippleops_ingest.connectors import delete_connector

        if not delete_connector(m.group(1), self._org_id(None)):
            self._json(404, {"error": "not found"})
            return
        self._json(
            200,
            {
                "status": "ok",
                "removed": m.group(1),
                "note": "The connection and its stored sign-in details are gone. What it already added to the graph stays; the graph cannot remove it yet.",
            },
        )

    def do_POST(self) -> None:  # noqa: N802
        self._bind_tenant()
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

        if path.rstrip("/") == "/v1/semantics":
            if not self._authorized():
                return
            from rippleops_ingest import semantics_config as sc

            try:
                body = self._read_json()
                sem = sc.save(self._org_id(body), sc.validate(body))
                self._json(200, {"config": sem.to_json()})
            except sc.SemanticsError as e:
                self._json(400, {"error": str(e)})
            return

        if path.rstrip("/") == "/v1/embed":
            # Internal (service token; the gateway does not route it): the graph embeds a question with the same
            # model that embedded the documents.
            if not self._authorized():
                return
            try:
                body = self._read_json()
                texts = body.get("texts")
                if not isinstance(texts, list) or not texts or len(texts) > 64 or not all(isinstance(t, str) for t in texts):
                    self._json(400, {"error": "texts: 1 to 64 strings"})
                    return
                from rippleops_ingest.embeddings import make_embedder

                emb = make_embedder()
                vectors = emb.embed_documents([t[:8000] for t in texts])
                self._json(200, {"vectors": vectors, "model": emb.model, "dims": emb.dimensions})
            except Exception as e:  # noqa: BLE001
                log.exception("embed_failed")
                self._json(500, {"error": str(e)})
            return

        if path.rstrip("/") == "/v1/connectors":
            if not self._authorized():
                return
            try:
                body = self._read_json()
                from rippleops_ingest.connectors import register_connector

                org = self._org_id(body)
                template_id = str(body.get("template_id") or body.get("catalog_id") or "")
                app_id = str(body.get("app_id") or body.get("id") or template_id or "")
                kind = str(body.get("kind") or "custom")
                mode = body.get("mode")
                transport = body.get("transport")
                endpoint = body.get("endpoint")
                command = body.get("command")
                metadata = body.get("metadata") if isinstance(body.get("metadata"), dict) else {}
                metadata = dict(metadata or {})
                for key in (
                    "path",
                    "base_url",
                    "email",
                    "project",
                    "secret_ref",
                    "api_token_ref",
                    "channel_id",
                    "folder_id",
                    "bot_token",
                    "owner",
                    "repo",
                    "drive_id",
                    "site_id",
                ):
                    if body.get(key):
                        metadata[key] = str(body[key])
                from rippleops_ingest.mcp_pull import RECIPES, CUSTOM

                recipe = RECIPES.get(template_id) or (CUSTOM if template_id == CUSTOM.id else None)
                if recipe and body.get("ingest_scope") not in (None, ""):
                    if str(body["ingest_scope"]) not in {"selected", "everything", "references"}:
                        raise ValueError("ingest_scope must be selected, everything or references")
                    metadata["ingest_scope"] = str(body["ingest_scope"])
                for key in recipe.fields if recipe else ():
                    if body.get(key) not in (None, "") and key not in {"endpoint", "auth_headers"}:
                        val = body[key]
                        metadata[key] = val if isinstance(val, (dict, list, int, float)) else str(val)
                if body.get("base_url") and not endpoint:
                    endpoint = body.get("base_url")
                if template_id:
                    metadata = dict(metadata or {})
                    metadata["template_id"] = template_id
                    if not mode or not kind or kind == "custom":
                        from rippleops_ingest.connectors import catalog_templates

                        tmpl = next((t for t in catalog_templates() if t["id"] == template_id), None)
                        if tmpl:
                            kind = tmpl["kind"]
                            mode = mode or tmpl["mode"]
                            transport = transport or tmpl["transport"]
                auth_headers = body.get("auth_headers") if isinstance(body.get("auth_headers"), dict) else None
                if endpoint and template_id in {CUSTOM.id, "custom-mcp"}:
                    from rippleops_ingest.url_guard import check_url

                    check_url(str(endpoint))
                conn = register_connector(
                    app_id=app_id,
                    name=str(body.get("name") or body.get("app_id") or template_id or app_id),
                    kind=kind,
                    description=str(body.get("description") or ""),
                    metadata=metadata or None,
                    org_id=org,
                    mode=str(mode) if mode else None,
                    transport=str(transport) if transport else None,
                    endpoint=str(endpoint) if endpoint is not None else None,
                    command=str(command) if command is not None else None,
                    auth_headers=auth_headers,
                    template_id=template_id or None,
                    status=str(body["status"]) if body.get("status") else None,
                )
                from rippleops_ingest.connectors import redact_secrets

                self._json(200, redact_secrets({"status": "ok", "connector": conn, "org_id": org}))
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("connector_register_failed")
                self._json(500, {"error": str(e)})
            return

        if path == "/v1/connectors/probe":
            # Before anything is saved: can this address be reached, and what tools does it offer? Nothing is called or stored.
            if not self._authorized():
                return
            from rippleops_ingest import mcp_pull, mcp_tools
            from rippleops_ingest.url_guard import UnsafeEndpoint, check_url

            body = self._read_json()
            headers = body.get("auth_headers")
            try:
                endpoint = check_url(str(body.get("endpoint") or ""))
                if headers is not None and not (isinstance(headers, dict) and all(isinstance(k, str) and isinstance(v, str) for k, v in headers.items())):
                    raise ValueError("auth_headers must be a set of header names and values")
                conn = {"id": "probe", "endpoint": endpoint, "metadata": {"template_id": mcp_pull.CUSTOM.id, "auth_headers": headers or {}}}
                tools = mcp_pull.discover(conn, mcp_pull.CUSTOM)
                self._json(200, {"reachable": True, "tool_count": len(tools), "tools": mcp_tools.describe(tools, None, None)})
            except (UnsafeEndpoint, ValueError) as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.warning("probe_failed", error=str(e)[:200])
                self._json(502, {"error": "Could not read tools from that address. Check that it is an MCP server over streamable HTTP and that the sign-in header is right."})
            return

        if path == "/v1/connectors/oauth/complete":
            # The browser came back from the server's sign-in page with a code (or a refusal).
            if not self._authorized():
                return
            from rippleops_ingest import mcp_oauth

            body = self._read_json()
            try:
                out = mcp_oauth.complete(self._org_id(None), (self.headers.get("X-RippleOps-User") or "").strip(), str(body.get("state") or ""), str(body.get("code") or ""), str(body.get("error") or ""))
                self._json(200, out)
            except KeyError:
                self._json(404, {"error": "This sign-in is not waiting any more. Start it again."})
            except mcp_oauth.NeedsSignIn as e:
                self._json(409, {"error": str(e), "needs_sign_in": True})
            except Exception as e:  # noqa: BLE001
                log.warning("mcp_oauth_complete_failed", error=str(e)[:200])
                self._json(502, {"error": "Signing in did not finish: " + str(e)[:160]})
            return

        m_oauth = re.fullmatch(r"/v1/connectors/([^/]+)/oauth/start", path)
        if m_oauth:
            if not self._authorized():
                return
            from rippleops_ingest import mcp_oauth
            from rippleops_ingest import connectors as store
            from rippleops_ingest.url_guard import UnsafeEndpoint

            org = self._org_id(None)
            conn = store.get_connector(m_oauth.group(1), org)
            if not conn:
                self._json(404, {"error": "not found"})
                return
            try:
                self._json(200, mcp_oauth.start(conn, org, (self.headers.get("X-RippleOps-User") or "").strip(), str(self._read_json().get("redirect_uri") or "")))
            except (UnsafeEndpoint, ValueError) as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.warning("mcp_oauth_start_failed", connector=m_oauth.group(1), error=str(e)[:200])
                self._json(502, {"error": "Could not start signing in: " + str(e)[:160]})
            return

        m_test = re.fullmatch(r"/v1/connectors/([^/]+)/test", path)
        if m_test:
            if not self._authorized():
                return
            try:
                from rippleops_ingest.mcp_client import test_connector

                org = self._org_id(self._read_json())
                from rippleops_ingest.connectors import redact_secrets

                result = test_connector(m_test.group(1), org_id=org)
                self._json(200, redact_secrets(result))
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("connector_test_failed")
                self._json(500, {"error": str(e)})
            return

        m_tools = re.fullmatch(r"/v1/connectors/([^/]+)/tools/(discover|approve)", path)
        if m_tools:
            if not self._authorized():
                return
            from rippleops_ingest import mcp_oauth, mcp_pull, mcp_tools
            from rippleops_ingest import connectors as store

            org = self._org_id(None)
            conn = store.get_connector(m_tools.group(1), org)
            if not conn:
                self._json(404, {"error": "not found"})
                return
            recipe = mcp_pull.recipe_for(conn)
            if recipe is None:
                self._json(400, {"error": "this source does not use MCP tools"})
                return
            allowed = recipe.tools or None
            try:
                # Always asks the server now: what is shown, and what is approved, is what the server offers today.
                tools = mcp_pull.discover(conn, recipe)
                if m_tools.group(2) == "approve":
                    body = self._read_json()
                    names = body.get("tools")
                    if not isinstance(names, list) or not all(isinstance(n, str) for n in names):
                        raise mcp_tools.ToolApprovalError("send the names of the tools to approve")
                    approval = mcp_tools.approve(names, tools, allowed, by=(self.headers.get("X-RippleOps-User") or "").strip())
                    patch: dict = {"metadata": {"tool_approval": approval, "tool_review": {}}}
                    if conn.get("status") == "needs_review":
                        patch.update({"status": "connected", "last_error": ""})
                    conn = store.update_connector(conn["id"], patch, org_id=org)
                current = (conn.get("metadata") or {}).get("tool_approval")
                self._json(200, store.redact_secrets({"tools": mcp_tools.describe(tools, current, allowed), "tools_state": store.tools_state(conn)}))
            except (mcp_tools.ToolApprovalError, ValueError) as e:
                self._json(400, {"error": str(e)})
            except mcp_oauth.NeedsSignIn as e:
                self._json(409, {"error": str(e), "needs_sign_in": True})
            except Exception as e:  # noqa: BLE001
                log.warning("tool_discovery_failed", connector=m_tools.group(1), error=str(e)[:200])
                self._json(502, {"error": "could not reach the server to read its tools: " + str(e)[:160]})
            return

        m_sync = re.fullmatch(r"/v1/connectors/([^/]+)/sync", path)
        if m_sync:
            if not self._authorized():
                return
            try:
                from rippleops_ingest.mcp_client import sync_connector

                org = self._org_id(self._read_json())
                from rippleops_ingest.connectors import redact_secrets

                result = sync_connector(m_sync.group(1), org_id=org)
                self._json(200, redact_secrets(result))
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("connector_sync_failed")
                self._json(500, {"error": str(e)})
            return

        # Webhook wake-ups (GitHub / Graph) — public with signature; no cursor advance.
        m_hook = re.fullmatch(r"/v1/webhooks/([^/]+)/([^/]+)", path)
        if m_hook and self.command == "POST":
            try:
                from rippleops_ingest.webhooks import handle_webhook

                # Graph subscription validation
                qs = urllib.parse.parse_qs(urllib.parse.urlparse(self.path).query)
                if "validationToken" in qs:
                    token = qs["validationToken"][0]
                    self.send_response(200)
                    self.send_header("Content-Type", "text/plain")
                    self.end_headers()
                    self.wfile.write(token.encode())
                    return
                raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                headers = {k: v for k, v in self.headers.items()}
                org = self.headers.get("X-RippleOps-Org") or None
                result = handle_webhook(m_hook.group(1), m_hook.group(2), headers=headers, body=raw, org_id=org)
                self._json(200, result)
            except ValueError as e:
                self._json(400, {"error": str(e)})
            except Exception as e:  # noqa: BLE001
                log.exception("webhook_failed")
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
    from rippleops_ingest import poller

    poller.start()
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
