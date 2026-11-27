"""Temporal workflow: data → llm → ontology → semantics → graph.

Runs when TEMPORAL_HOST is set. Otherwise the HTTP worker executes stages in-process.
"""

from __future__ import annotations

import asyncio
import os
from datetime import timedelta
from typing import Any

from rippleops_ingest.staged_pipeline import notify_auth_job, run_staged_pipeline

try:
    from temporalio import activity, workflow
    from temporalio.client import Client
    from temporalio.worker import Worker
except ImportError:  # pragma: no cover
    activity = None  # type: ignore
    workflow = None  # type: ignore
    Client = None  # type: ignore
    Worker = None  # type: ignore


TASK_QUEUE = os.getenv("TEMPORAL_TASK_QUEUE", "rippleops-ingest")


if activity is not None:

    @activity.defn(name="run_ingest_stages")
    async def run_ingest_stages(job_id: str) -> dict[str, Any]:
        def on_stage(stage: str, detail: dict[str, Any]) -> None:
            status = "running" if stage != "graph" else "completed"
            notify_auth_job(job_id, status, stage, detail)

        notify_auth_job(job_id, "running", "queued", {"msg": "workflow started"})
        # Run sync pipeline in a thread so we don't block the worker loop.
        result = await asyncio.to_thread(run_staged_pipeline, on_stage=on_stage)
        notify_auth_job(job_id, "completed", "graph", result)
        return result

    @workflow.defn(name="IngestKnowledgeWorkflow")
    class IngestKnowledgeWorkflow:
        @workflow.run
        async def run(self, job_id: str) -> dict[str, Any]:
            return await workflow.execute_activity(
                run_ingest_stages,
                job_id,
                start_to_close_timeout=timedelta(minutes=30),
            )


async def start_worker() -> None:
    if Client is None:
        raise RuntimeError("temporalio not installed")
    host = os.getenv("TEMPORAL_HOST", "localhost:7233")
    namespace = os.getenv("TEMPORAL_NAMESPACE", "default")
    client = await Client.connect(host, namespace=namespace)
    worker = Worker(
        client,
        task_queue=TASK_QUEUE,
        workflows=[IngestKnowledgeWorkflow],
        activities=[run_ingest_stages],
    )
    await worker.run()


async def start_workflow(job_id: str) -> str:
    if Client is None:
        raise RuntimeError("temporalio not installed")
    host = os.getenv("TEMPORAL_HOST", "localhost:7233")
    namespace = os.getenv("TEMPORAL_NAMESPACE", "default")
    client = await Client.connect(host, namespace=namespace)
    handle = await client.start_workflow(
        IngestKnowledgeWorkflow.run,
        job_id,
        id=f"ingest-{job_id}",
        task_queue=TASK_QUEUE,
    )
    return handle.id


def temporal_enabled() -> bool:
    return bool(os.getenv("TEMPORAL_HOST", "").strip()) and Client is not None
