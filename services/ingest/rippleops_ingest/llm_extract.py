"""LLM (or heuristic) entity extraction stage before ontology mapping."""

from __future__ import annotations

import json
import os
from typing import Any

import httpx

from rippleops_ingest.extract import extract_from_text


def llm_extract_chunk(text: str, chunk_id: str) -> dict[str, Any]:
    """Prefer Gemini JSON extract when key present; else regex heuristics."""
    key = os.getenv("GEMINI_API_KEY", "").strip()
    if not key:
        ex = extract_from_text(text, chunk_id)
        return {"entities": ex.entities, "edges": ex.edges, "mentions": ex.mentions, "mode": "heuristic"}

    model = os.getenv("GEMINI_EXTRACT_MODEL", "gemini-2.0-flash")
    prompt = (
        "Extract plant maintenance entities as JSON with keys entities, edges, mentions. "
        "Entity labels: Machine, Part, Ticket, Fault, Bin. "
        "Return only JSON.\n\nTEXT:\n"
        + text[:4000]
    )
    url = (
        os.getenv("GEMINI_API_BASE", "https://generativelanguage.googleapis.com/v1beta")
        + f"/models/{model}:generateContent"
    )
    try:
        # The key goes in a header, never the URL: error messages carry the URL and end up in logs.
        r = httpx.post(
            url,
            headers={"x-goog-api-key": key},
            json={"contents": [{"parts": [{"text": prompt}]}]},
            timeout=60.0,
        )
        r.raise_for_status()
        data = r.json()
        raw = data["candidates"][0]["content"]["parts"][0]["text"]
        raw = raw.strip().removeprefix("```json").removeprefix("```").removesuffix("```").strip()
        parsed = json.loads(raw)
        return {
            "entities": parsed.get("entities") or [],
            "edges": parsed.get("edges") or [],
            "mentions": parsed.get("mentions") or [],
            "mode": "llm",
        }
    except Exception:  # noqa: BLE001
        ex = extract_from_text(text, chunk_id)
        return {"entities": ex.entities, "edges": ex.edges, "mentions": ex.mentions, "mode": "heuristic_fallback"}
