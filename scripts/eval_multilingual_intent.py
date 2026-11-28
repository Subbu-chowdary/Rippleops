#!/usr/bin/env python3
"""P5 eval gate: score multilingual queries against voice rule synonyms (offline).

Does not call Live; checks that Telugu/Hindi/English fixtures contain expected terms
and that plant intent keywords remain detectable after lowercasing / code-switch.
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
FIXTURE = ROOT / "evaluations" / "multilingual" / "queries.jsonl"

INTENT_HINTS = {
    "search_knowledge": ["pressure", "compressor", "seal", "fault", "drop", "leak"],
    "check_inventory": ["stock", "inventory", "bin", "qty", "unda", "hai"],
    "propose_work_order": ["work order", "create", "assign", "cheyyi", "banao", "ticket"],
}


def normalize(s: str) -> str:
    return re.sub(r"\s+", " ", (s or "").lower()).strip()


def score_row(row: dict) -> tuple[bool, str]:
    q = normalize(row.get("query") or "")
    intent = row.get("expect_intent") or ""
    terms = [normalize(t) for t in (row.get("expect_terms") or []) if t]
    if terms and not any(t in q for t in terms):
        # Code-switch rows may keep English anchors in expect_terms.
        hints = INTENT_HINTS.get(intent) or []
        if not any(h in q for h in hints):
            return False, f"missing terms/hints for {intent}"
    hints = INTENT_HINTS.get(intent) or []
    if hints and not any(h in q for h in hints) and not terms:
        return False, f"no intent hint matched for {intent}"
    return True, "ok"


def main() -> int:
    if not FIXTURE.exists():
        print("missing fixture", FIXTURE, file=sys.stderr)
        return 2
    rows = [json.loads(line) for line in FIXTURE.read_text(encoding="utf-8").splitlines() if line.strip()]
    ok = 0
    for row in rows:
        good, msg = score_row(row)
        if good:
            ok += 1
        else:
            print(f"FAIL {row.get('id')}: {msg} :: {row.get('query')}")
    total = len(rows)
    print(f"multilingual_intent {ok}/{total}")
    return 0 if ok == total else 1


if __name__ == "__main__":
    raise SystemExit(main())
