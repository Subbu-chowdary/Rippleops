"""Independent stage worker: claim → process → complete/fail (DLQ on max attempts).

Run: python -m rippleops_ingest.stage_worker --stage connector-fetch --once
"""

from __future__ import annotations

import argparse
import os
import time
from typing import Any, Callable

from rippleops_ingest.control_plane import STAGE_FETCH, STAGE_PARSE
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.stage_queue import claim, complete, fail

log = get_logger("ingest.stage_worker")

Handler = Callable[[dict[str, Any]], dict[str, Any]]


def _handle_fetch(run: dict[str, Any]) -> dict[str, Any]:
    """Fetch stage: payload already carries enough for Jira immediate ingest; ack only.

    Full re-fetch hooks land when object storage + raw keys are wired.
    """
    payload = run.get("payload") if isinstance(run.get("payload"), dict) else {}
    # Detail may hold payload when claim returns StageRun without payload column in JSON —
    # workers should treat missing payload as no-op success for already-ingested sync path.
    return {"acked": True, "external_id": run.get("external_id"), "provider": payload.get("provider")}


def _handle_parse(run: dict[str, Any]) -> dict[str, Any]:
    return {"acked": True, "note": "parse handled inline by sync for MVP; queue enables resume"}


HANDLERS: dict[str, Handler] = {
    STAGE_FETCH: _handle_fetch,
    STAGE_PARSE: _handle_parse,
}


def process_once(stage: str, *, owner: str = "ingest-worker", limit: int = 5) -> int:
    runs = claim(stage, owner=owner, limit=limit)
    processed = 0
    handler = HANDLERS.get(stage)
    for run in runs:
        rid = int(run.get("id") or 0)
        if not rid:
            continue
        try:
            if handler is None:
                complete(rid, {"skipped": True, "reason": f"no handler for {stage}"})
            else:
                detail = handler(run)
                complete(rid, detail)
            processed += 1
        except Exception as e:  # noqa: BLE001
            log.warning("stage_handler_failed", stage=stage, id=rid, error=str(e))
            fail(rid, str(e), detail={"stage": stage})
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
