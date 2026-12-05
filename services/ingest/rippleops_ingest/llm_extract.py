"""Entity extraction before ontology mapping: rules by default, Gemini only when asked for.

RIPPLEOPS_EXTRACT_MODE:
  rules  - deterministic patterns only (rules_extract); no language model, no network. The default.
  llm    - Gemini JSON extraction; falls back to rules when the call fails.
  auto   - Gemini when a key is set, otherwise rules.
"""

from __future__ import annotations

import json
import os
from typing import Any

import httpx

from rippleops_ingest.rules_extract import Resolver, extract_rules


def extract_mode() -> str:
    mode = os.getenv("RIPPLEOPS_EXTRACT_MODE", "rules").strip().lower()
    return mode if mode in {"rules", "llm", "auto"} else "rules"


def _rules(text: str, chunk_id: str, resolver: Resolver | None, mode: str, semantics: Any = None) -> dict[str, Any]:
    ex = extract_rules(text, chunk_id, resolver, semantics)
    return {"entities": ex.entities, "edges": ex.edges, "mentions": ex.mentions, "mode": mode}


def llm_extract_chunk(text: str, chunk_id: str, resolver: Resolver | None = None, semantics: Any = None) -> dict[str, Any]:
    """Extract entities and relationships from one chunk; see the module note for the modes."""
    mode = extract_mode()
    key = os.getenv("GEMINI_API_KEY", "").strip()
    if mode == "rules" or not key:
        return _rules(text, chunk_id, resolver, "rules", semantics)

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
        return _rules(text, chunk_id, resolver, "rules_fallback", semantics)
