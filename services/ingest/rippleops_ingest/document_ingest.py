"""Ingest a single connector/app document into the graph (data→llm→ontology→semantics→graph)."""

from __future__ import annotations

import hashlib
import os
import re
from pathlib import Path
from typing import Any

from rippleops_ingest.chunker import chunk_document
from rippleops_ingest.embeddings import Embedder, make_embedder
from rippleops_ingest.llm_extract import llm_extract_chunk
from rippleops_ingest.logging_setup import get_logger
from rippleops_ingest.ontology import map_ontology
from rippleops_ingest.parse import ParsedDoc
from rippleops_ingest.semantics import enrich_semantics
from rippleops_ingest.relevance import filter_batch
from rippleops_ingest.staged_pipeline import _headers, _post_with_retries

log = get_logger("ingest.document")


def _slug(s: str) -> str:
    s = re.sub(r"[^a-zA-Z0-9._-]+", "-", (s or "").strip().lower())
    return (s.strip("-") or "doc")[:80]


def stage_document(
    *,
    connector_id: str,
    title: str,
    text: str,
    language: str = "en",
    content_type: str = "txt",
    corpus_dir: str | Path | None = None,
    doc_id: str | None = None,
    metadata: dict[str, Any] | None = None,
    org_id: str | None = None,
) -> Path:
    """Write a connector document under data/corpus/{org}/connectors/<app>/ for pipeline pickup."""
    corpus = Path(corpus_dir or os.getenv("RIPPLEOPS_CORPUS_PATH", "./data/corpus"))
    app = _slug(connector_id)
    org = _slug(org_id or os.getenv("RIPPLEOPS_ORG_ID", "") or "") if (org_id or os.getenv("RIPPLEOPS_ORG_ID")) else ""
    out_dir = (corpus / org / "connectors" / app) if org else (corpus / "connectors" / app)
    out_dir.mkdir(parents=True, exist_ok=True)
    if not doc_id:
        digest = hashlib.sha1(f"{title}\n{text[:200]}".encode()).hexdigest()[:10]
        doc_id = f"{app}-{digest}"
    else:
        doc_id = _slug(doc_id)
    suffix = ".md" if content_type in ("md", "markdown") else ".txt"
    if content_type == "json":
        suffix = ".json"
    path = out_dir / f"{doc_id}{suffix}"
    header = f"# {title}\n\n"
    if metadata:
        header += "<!-- connector metadata: " + ", ".join(f"{k}={v}" for k, v in metadata.items()) + " -->\n\n"
    if suffix == ".json":
        import json

        path.write_text(
            json.dumps({"title": title, "text": text, "language": language, "metadata": metadata or {}}, indent=2),
            encoding="utf-8",
        )
    else:
        path.write_text(header + text, encoding="utf-8")
    log.info("connector_doc_staged", path=str(path), connector_id=connector_id, doc_id=doc_id)
    return path


def ingest_text_document(
    *,
    connector_id: str,
    title: str,
    text: str,
    language: str = "en",
    content_type: str = "txt",
    doc_id: str | None = None,
    metadata: dict[str, Any] | None = None,
    graph_url: str | None = None,
    embedder: Embedder | None = None,
    stage: bool = True,
    org_id: str | None = None,
) -> dict[str, Any]:
    """Stage (optional) + embed/extract/ontology/semantics + POST one batch to graph."""
    if not text or not str(text).strip():
        raise ValueError("text is required")
    api = (graph_url or os.getenv("GRAPH_SERVICE_URL", "http://127.0.0.1:8081")).rstrip("/")
    embedder = embedder or make_embedder()
    org = (org_id or os.getenv("RIPPLEOPS_ORG_ID", "")).strip() or None
    staged_path = None
    if stage:
        staged_path = stage_document(
            connector_id=connector_id,
            title=title,
            text=text,
            language=language,
            content_type=content_type,
            doc_id=doc_id,
            metadata=metadata,
            org_id=org,
        )

    digest = hashlib.sha1(f"{connector_id}:{title}:{text[:120]}".encode()).hexdigest()[:12]
    resolved_id = doc_id or f"doc-{_slug(connector_id)}-{digest}"
    if not resolved_id.startswith("doc-"):
        resolved_id = f"doc-{resolved_id}"

    doc = ParsedDoc(
        doc_id=resolved_id,
        title=title or resolved_id,
        text=text,
        language=language or "en",
        source_path=str(staged_path) if staged_path else f"mcp://{connector_id}/{resolved_id}",
        content_type=content_type or "txt",
    )
    chunks = chunk_document(doc)
    vectors = embedder.embed_documents([c.text for c in chunks]) if chunks else []
    if len(vectors) != len(chunks):
        raise RuntimeError(f"embed size mismatch: {len(vectors)} vs {len(chunks)}")

    from rippleops_ingest.claims import extract_claims, flatten_claim_batch

    meta = metadata or {}
    source_version = str(meta.get("source_version") or "1")
    principals = meta.get("principals")
    if not isinstance(principals, list):
        principals = ["*"]
    principals = [str(p) for p in principals]

    entities: dict[str, dict] = {}
    edges: list[dict] = []
    chunk_payload = []
    claim_items: list[dict] = []
    from rippleops_ingest.graph_resolver import make_graph_resolver

    from rippleops_ingest.semantics_config import load as load_semantics

    resolver = make_graph_resolver(api, _headers(org))
    semantics = load_semantics(org)
    for chunk, vec in zip(chunks, vectors, strict=True):
        extracted = llm_extract_chunk(chunk.text, chunk.id, resolver, semantics)
        for ent in extracted["entities"]:
            entities[ent["id"]] = ent
        evidence_kind = str(meta.get("evidence_kind") or "")
        for e in extracted["edges"]:
            # A relationship read from a report (a chat message) says what someone said, not what is established.
            if evidence_kind and e.get("type") != "MENTIONS":
                e.setdefault("properties", {})["evidence_kind"] = evidence_kind
        edges.extend(extracted["edges"])
        mentions = list(extracted.get("mentions") or [])
        mentions.append(f"connector:{connector_id}")
        claim_items.extend(extract_claims(chunk.text, chunk.id, doc_id=resolved_id, doc_version=source_version))
        chunk_payload.append(
            {
                "id": chunk.id,
                "doc_id": chunk.doc_id,
                "text": chunk.text,
                "language": chunk.language,
                "page": chunk.page,
                "mentions": mentions,
                "embedding": vec,
                "principals": principals,
                "permission_policy_id": str(meta.get("permission_policy_id") or ""),
                "doc_version": source_version,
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

    ont = map_ontology(list(entities.values()), edges)
    # Tag connector entity
    connector_node = {
        "id": f"connector-{_slug(connector_id)}",
        "labels": ["Connector"],
        "properties": {
            "code": connector_id,
            "name": connector_id,
            "source": "mcp",
            "ontology_primitive": "Source",
            **(metadata or {}),
        },
    }
    ont["entities"].append(connector_node)
    edges.append(
        {
            "id": f"e-{resolved_id}-connector",
            "type": "FROM_CONNECTOR",
            "from": resolved_id,
            "to": connector_node["id"],
            "properties": {},
        }
    )
    sem = enrich_semantics(chunk_payload, ont)

    seen: set[str] = set()
    uniq_edges = []
    for e in sem["edges"] + [edges[-1]]:
        if e["id"] in seen:
            continue
        seen.add(e["id"])
        uniq_edges.append(e)

    chunks_t2, ents_t2, edges_t2, rel_stats = filter_batch(sem["chunks"], sem["entities"], uniq_edges)
    claim_nodes, claim_edges = flatten_claim_batch(claim_items)
    version_id = f"{resolved_id}@v{source_version}"
    edges_t2 = list(edges_t2) + claim_edges + [
        {
            "id": f"e-{resolved_id}-has-version-{source_version}",
            "type": "HAS_VERSION",
            "from": resolved_id,
            "to": version_id,
            "properties": {},
        }
    ]
    for c in chunks_t2:
        edges_t2.append(
            {
                "id": f"e-{c['id']}-version",
                "type": "FROM_VERSION",
                "from": c["id"],
                "to": version_id,
                "properties": {},
            }
        )
    payload = {
        "documents": [
            {
                "id": resolved_id,
                "labels": ["Document"],
                "properties": {
                    "title": doc.title,
                    "language": doc.language,
                    "source_path": doc.source_path,
                    "content_type": doc.content_type,
                    "connector_id": connector_id,
                    "ontology_primitive": "Source",
                    "schema_version": "enterprise-v1",
                },
            }
        ],
        "document_versions": [
            {
                "id": version_id,
                "labels": ["DocumentVersion"],
                "properties": {
                    "doc_id": resolved_id,
                    "source_version": source_version,
                    "connector_id": connector_id,
                    "external_id": str(meta.get("external_id") or ""),
                    "ontology_primitive": "Source",
                    "schema_version": "enterprise-v1",
                },
            }
        ],
        "chunks": chunks_t2,
        "entities": ents_t2,
        "claims": claim_nodes,
        "edges": edges_t2,
    }
    retries = max(1, int(os.getenv("RIPPLEOPS_INGEST_RETRIES", "3")))
    _post_with_retries(f"{api}/v1/ingest/batch", payload, _headers(org), retries)

    if org:
        from rippleops_ingest.control_plane import STAGE_GRAPH_WRITE, idempotency_key, record_stage_run

        meta = metadata or {}
        ext = str(meta.get("external_id") or resolved_id)
        ver = str(meta.get("source_version") or "1")
        record_stage_run(
            job_id=f"doc-{resolved_id}",
            org_id=org,
            stage=STAGE_GRAPH_WRITE,
            status="completed",
            idempotency_key=idempotency_key(org, connector_id, ext, ver, STAGE_GRAPH_WRITE),
            connector_id=connector_id,
            external_id=ext,
            source_version=ver,
            detail={"doc_id": resolved_id, "chunks": len(chunks_t2)},
        )

    result = {
        "status": "ok",
        "connector_id": connector_id,
        "doc_id": resolved_id,
        "org_id": org,
        "chunks": len(chunks_t2),
        "entities": len(ents_t2),
        "edges": len(edges_t2),
        "relevance": rel_stats,
        "staged_path": str(staged_path) if staged_path else None,
        "embed_model": embedder.model,
        "pipeline": "mcp→data→extract→ontology→semantics→relevance→graph",
    }
    log.info("connector_doc_ingested", **{k: result[k] for k in ("connector_id", "doc_id", "chunks")})
    return result
