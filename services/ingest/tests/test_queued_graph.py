"""Queued ingest must write to the graph it was created for, never leak between runs, and never cross organisations.

These tests run the real queue client, the real stage worker and the real ingest-to-graph call. The two services on the
other side are small in-memory fakes: the auth service's stage queue (mirroring its claim, complete, retry and
"same key replaces the payload" behaviour) and the graph service (which records the headers it receives).
"""
from __future__ import annotations

import json
from typing import Any

import httpx
import pytest

from rippleops_ingest import stage_queue
from rippleops_ingest import stage_worker as sw
from rippleops_ingest.control_plane import (
    STAGE_CHUNK,
    STAGE_EMBED,
    STAGE_EXTRACT,
    STAGE_FETCH,
    STAGE_GRAPH_WRITE,
    STAGE_PARSE,
    STAGE_VALIDATE,
)
from rippleops_ingest.tenant_context import STORE_KEY, key_belongs_to_org

GRAPH = "0123456789ab"
ALL_STAGES = [STAGE_FETCH, STAGE_PARSE, STAGE_CHUNK, STAGE_EMBED, STAGE_EXTRACT, STAGE_VALIDATE, STAGE_GRAPH_WRITE]


class _Resp:
    def __init__(self, data: Any, status: int = 200):
        self._data, self.status_code, self.text = data, status, json.dumps(data)

    def json(self) -> Any:
        return self._data

    def raise_for_status(self) -> None:
        if self.status_code >= 400:
            raise httpx.HTTPStatusError("error", request=None, response=None)  # type: ignore[arg-type]


class FakeServices:
    """The auth stage queue and the graph service, behind one patched httpx.post."""

    def __init__(self) -> None:
        self.runs: list[dict[str, Any]] = []
        self.graph_posts: list[dict[str, Any]] = []  # headers the graph service received, in order
        self.other_posts: list[str] = []

    # -- helpers for tests -------------------------------------------------------------------------------------------
    def add_raw(self, **run: Any) -> dict[str, Any]:
        """Put a run straight into the queue, bypassing the client (as a tampered or older row would be)."""
        base = {"id": len(self.runs) + 1, "job_id": "job-1", "connector_id": "conn-1", "external_id": "DOC-1",
                "source_version": "v1", "status": "queued", "attempt": 1, "max_attempts": 5, "payload": {}, "next_stage": ""}
        base.update(run)
        base.setdefault("idempotency_key", f"raw-{base['id']}")
        self.runs.append(base)
        return base

    def by_stage(self, stage: str) -> list[dict[str, Any]]:
        return [r for r in self.runs if r["stage"] == stage]

    # -- the fake endpoints ------------------------------------------------------------------------------------------
    def post(self, url: str, *args: Any, **kwargs: Any) -> _Resp:
        path = url.split("://", 1)[-1].split("/", 1)[-1]
        path = "/" + path
        body = json.loads(kwargs["content"]) if "content" in kwargs else (kwargs.get("json") or {})
        if path == "/v1/internal/stage-queue/enqueue":
            return _Resp(self._enqueue(body))
        if path == "/v1/internal/stage-queue/claim":
            return _Resp({"stages": self._claim(body)})
        if path.startswith("/v1/internal/stage-queue/") and path.endswith("/complete"):
            return _Resp(self._complete(int(path.split("/")[-2])))
        if path.startswith("/v1/internal/stage-queue/") and path.endswith("/fail"):
            return _Resp(self._fail(int(path.split("/")[-2]), body))
        if path == "/v1/ingest/batch":
            self.graph_posts.append(dict(kwargs.get("headers") or {}))
            return _Resp({"ok": True})
        self.other_posts.append(path)
        return _Resp({})

    def _enqueue(self, b: dict[str, Any]) -> dict[str, Any]:
        for r in self.runs:  # same key = same job: a still-queued one gets its payload replaced (as in the real store)
            if r["idempotency_key"] == b["idempotency_key"]:
                if r["status"] not in ("completed", "dead_letter", "running"):
                    r["status"] = "queued"
                r["payload"] = b["payload"]
                if b.get("next_stage"):
                    r["next_stage"] = b["next_stage"]
                return {"id": r["id"]}
        run = self.add_raw(job_id=b["job_id"], org_id=b["org_id"], connector_id=b["connector_id"], external_id=b["external_id"],
                           source_version=b["source_version"], stage=b["stage"], idempotency_key=b["idempotency_key"],
                           payload=b["payload"], next_stage=b.get("next_stage", ""), max_attempts=b.get("max_attempts", 5))
        return {"id": run["id"]}

    def _claim(self, b: dict[str, Any]) -> list[dict[str, Any]]:
        out = []
        for r in self.runs:
            if r["stage"] == b["stage"] and r["status"] == "queued" and len(out) < b["limit"]:
                r["status"] = "running"
                out.append(json.loads(json.dumps(r)))
        return out

    def _complete(self, rid: int) -> dict[str, Any]:
        r = next(x for x in self.runs if x["id"] == rid)
        r["status"] = "completed"
        if r.get("next_stage"):  # the real store queues the next stage with the same payload
            self._enqueue({**{k: r[k] for k in ("job_id", "org_id", "connector_id", "external_id", "source_version")},
                           "stage": r["next_stage"], "idempotency_key": r["idempotency_key"] + "|" + r["next_stage"],
                           "payload": r["payload"], "next_stage": ""})
        return {"id": rid}

    def _fail(self, rid: int, b: dict[str, Any]) -> dict[str, Any]:
        r = next(x for x in self.runs if x["id"] == rid)
        r["attempt"] += 1
        r["error"] = b.get("error")
        r["status"] = "dead_letter" if r["attempt"] > r["max_attempts"] else "queued"
        return {"id": rid}


@pytest.fixture
def svc(monkeypatch, tmp_path):
    fake = FakeServices()
    monkeypatch.setattr(httpx, "post", fake.post)
    monkeypatch.setenv("RIPPLEOPS_CORPUS_PATH", str(tmp_path))
    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc-test")
    monkeypatch.setenv("GRAPH_SERVICE_URL", "http://graph.test")
    monkeypatch.setenv("AUTH_SERVICE_URL", "http://auth.test")
    monkeypatch.delenv("RIPPLEOPS_ORG_ID", raising=False)
    assert STORE_KEY.get() is None
    return fake


def queue_job(org: str, ext: str = "DOC-1", store_key: str | None = None) -> None:
    stage_queue.enqueue(
        job_id="job-1", org_id=org, stage=STAGE_FETCH, idempotency_key=f"{org}|conn-1|{ext}|v1|tv|{STAGE_FETCH}",
        connector_id="conn-1", external_id=ext, source_version="v1", next_stage=STAGE_PARSE, store_key=store_key,
        payload={"provider": "jira", "text": "Compressor pressure drop on LINE3-COMP fixed by replacing the seal.", "title": ext},
    )


def drain() -> None:
    for stage in ALL_STAGES:
        sw.process_once(stage, limit=10)


def store_keys(fake: FakeServices) -> list[str | None]:
    return [h.get("X-RippleOps-Store-Key") for h in fake.graph_posts]


# --- the fix -----------------------------------------------------------------------------------------------------------


def test_a_job_created_for_a_graph_is_written_to_that_graph(svc):
    key = f"org-a--g{GRAPH}"
    token = STORE_KEY.set(key)  # what the gateway's header does for the request that creates the job
    try:
        queue_job("org-a")
    finally:
        STORE_KEY.reset(token)
    drain()
    # (Stages can run twice today because the worker and the queue each chain the next stage under different keys; that
    # is separate from this fix. What matters is that every write that happens carries the graph.)
    assert store_keys(svc) and set(store_keys(svc)) == {key}, "every stage must carry the graph through to the write"
    assert all(h.get("X-RippleOps-Org") == "org-a" for h in svc.graph_posts)
    assert STORE_KEY.get() is None, "the worker must not leave a graph bound after a run"


def test_a_job_queued_before_graphs_were_recorded_still_uses_the_default_graph(svc):
    svc.add_raw(org_id="org-a", stage=STAGE_GRAPH_WRITE, payload={"text": "old job text about the seal", "title": "old"})
    sw.process_once(STAGE_GRAPH_WRITE)
    assert len(svc.graph_posts) == 1
    assert "X-RippleOps-Store-Key" not in svc.graph_posts[0]


def test_one_runs_graph_does_not_leak_into_the_next_run_in_the_same_batch(svc):
    key = f"org-a--g{GRAPH}"
    svc.add_raw(org_id="org-a", stage=STAGE_GRAPH_WRITE, payload={"text": "first document text", "title": "one", "store_key": key})
    svc.add_raw(org_id="org-a", stage=STAGE_GRAPH_WRITE, payload={"text": "second document text", "title": "two"}, external_id="DOC-2")
    sw.process_once(STAGE_GRAPH_WRITE, limit=5)
    assert store_keys(svc) == [key, None], "the second (old) job must not inherit the first job's graph"
    assert STORE_KEY.get() is None


def test_the_default_graph_is_recorded_too(svc):
    token = STORE_KEY.set("org-a")  # the default graph's store key is the organisation's own id
    try:
        queue_job("org-a")
    finally:
        STORE_KEY.reset(token)
    drain()
    assert store_keys(svc) and set(store_keys(svc)) == {"org-a"}


@pytest.mark.parametrize(
    "bad_key",
    ["org-b", f"org-b--g{GRAPH}", f"org-a-evil--g{GRAPH}", "org-ab", "org-a--gXYZ", "org-a--g0123456789abc", "org-a/../org-b", f"org-a--g{GRAPH}--g{GRAPH}"],
)
def test_a_job_naming_another_organisations_store_is_refused_and_writes_nothing(svc, bad_key):
    row = svc.add_raw(org_id="org-a", stage=STAGE_GRAPH_WRITE, payload={"text": "tampered payload text", "title": "x", "store_key": bad_key})
    sw.process_once(STAGE_GRAPH_WRITE)
    assert svc.graph_posts == [], f"{bad_key!r} reached the graph service"
    assert "outside its organisation" in str(row.get("error")), row
    assert STORE_KEY.get() is None


def test_other_stages_refuse_a_foreign_store_key_before_running_the_handler(svc):
    row = svc.add_raw(org_id="org-a", stage=STAGE_PARSE, payload={"text": "x", "store_key": f"org-b--g{GRAPH}"}, next_stage=STAGE_CHUNK)
    sw.process_once(STAGE_PARSE)
    assert "outside its organisation" in str(row.get("error"))
    assert svc.by_stage(STAGE_CHUNK) == [], "a refused run must not queue its next stage"


def test_an_exhausted_refused_job_ends_in_the_dead_letter_queue(svc):
    row = svc.add_raw(org_id="org-a", stage=STAGE_GRAPH_WRITE, max_attempts=2, payload={"text": "tampered", "store_key": "org-b"})
    for _ in range(4):
        sw.process_once(STAGE_GRAPH_WRITE)
    assert row["status"] == "dead_letter"
    assert svc.graph_posts == []


# --- enqueue ---------------------------------------------------------------------------------------------------------------


def test_enqueue_records_the_bound_graph_and_ignores_one_inside_the_payload(svc):
    token = STORE_KEY.set(f"org-a--g{GRAPH}")
    try:
        stage_queue.enqueue(job_id="j", org_id="org-a", stage=STAGE_FETCH, idempotency_key="k1", payload={"store_key": "org-b", "n": 1})
    finally:
        STORE_KEY.reset(token)
    assert svc.runs[0]["payload"] == {"n": 1, "store_key": f"org-a--g{GRAPH}"}

    stage_queue.enqueue(job_id="j", org_id="org-a", stage=STAGE_FETCH, idempotency_key="k2", payload={"store_key": "org-b"})
    assert "store_key" not in svc.runs[1]["payload"], "with no graph bound, a key inside the payload must be dropped, not kept"


def test_an_explicit_empty_store_key_means_the_default_graph_even_when_one_is_bound(svc):
    token = STORE_KEY.set(f"org-a--g{GRAPH}")
    try:
        stage_queue.enqueue(job_id="j", org_id="org-a", stage=STAGE_FETCH, idempotency_key="k1", store_key="")
    finally:
        STORE_KEY.reset(token)
    assert "store_key" not in svc.runs[0]["payload"]
    assert svc.runs[0]["idempotency_key"] == "k1", "a job without a graph keeps its old key"


def test_the_same_document_queued_for_two_graphs_is_two_jobs_and_neither_is_redirected(svc):
    a, b = f"org-a--g{GRAPH}", "org-a--gffffffffffff"
    queue_job("org-a", store_key=a)
    queue_job("org-a", store_key=b)
    fetches = svc.by_stage(STAGE_FETCH)
    assert len(fetches) == 2, "the second graph's job must not replace the first one's payload"
    assert sorted(r["payload"]["store_key"] for r in fetches) == sorted([a, b])
    assert len({r["idempotency_key"] for r in fetches}) == 2
    queue_job("org-a", store_key=a)  # a genuine repeat for the same graph is still the same job
    assert len(svc.by_stage(STAGE_FETCH)) == 2


def test_queue_keys_never_collide_across_organisations(svc):
    queue_job("org-a", store_key="org-a")
    queue_job("org-b", store_key="org-b")
    assert len(svc.by_stage(STAGE_FETCH)) == 2


# --- the real source of queued jobs ----------------------------------------------------------------------------------------------


def test_a_jira_sync_queues_its_jobs_for_the_graph_the_request_selected(svc, monkeypatch):
    from rippleops_ingest import jira_sync

    issue = {"key": "PAY-1", "fields": {"summary": "Outage", "description": "Restart payments", "updated": "2026-11-28T10:00:00.000+0000"}}

    def handler(req: httpx.Request) -> httpx.Response:
        if req.url.path.endswith("/myself"):
            return httpx.Response(200, json={"accountId": "x"})
        return httpx.Response(200, json={"issues": [issue], "total": 1})

    monkeypatch.setattr(jira_sync, "_client", lambda base, email, token: httpx.Client(base_url=base, transport=httpx.MockTransport(handler)))
    monkeypatch.setattr(jira_sync, "ingest_text_document", lambda **kw: {"chunks": 1})
    monkeypatch.setattr(jira_sync, "upsert_source_object", lambda **kw: None)
    monkeypatch.setattr(jira_sync, "record_stage_run", lambda **kw: None)
    monkeypatch.setattr(jira_sync, "set_cursor", lambda *a, **kw: None)
    monkeypatch.setattr("rippleops_ingest.connectors.update_connector", lambda *a, **kw: None)
    conn = {"id": "conn-1", "metadata": {"base_url": "https://x.atlassian.net", "email": "a@b.example", "project": "PAY", "api_token": "tok"}}

    key = f"org-a--g{GRAPH}"
    token = STORE_KEY.set(key)
    try:
        jira_sync.sync_jira(conn, "org-a", job_id="job-9")
    finally:
        STORE_KEY.reset(token)
    queued = svc.by_stage(STAGE_FETCH)
    assert len(queued) == 1 and queued[0]["payload"]["store_key"] == key
    assert queued[0]["idempotency_key"].endswith(f"|graph={key}")


# --- the organisation check -----------------------------------------------------------------------------------------------------------


@pytest.mark.parametrize(
    "key,org,ok",
    [
        ("org-a", "org-a", True),
        (f"org-a--g{GRAPH}", "org-a", True),
        ("org-b", "org-a", False),
        (f"org-ab--g{GRAPH}", "org-a", False),
        (f"org-a--g{GRAPH}", "org-ab", False),
        ("", "org-a", False),
        ("org-a", "", False),
        ("  org-a  ", "org-a", True),
        (f"org-a--G{GRAPH.upper()}", "org-a", False),
    ],
)
def test_key_belongs_to_org(key, org, ok):
    assert key_belongs_to_org(key, org) is ok
