"""Which graph of the organisation the current request, or queued stage run, writes to.

The gateway has already checked that the signed-in user may write to the graph and sends the graph's store key. This
carries it to the graph service without threading an argument through every function. It is per request and per queued
run, never global. It lives in its own small module so the queue client can use it without importing the pipeline.
"""

from __future__ import annotations

import re
from contextvars import ContextVar

STORE_KEY: ContextVar[str | None] = ContextVar("rippleops_store_key", default=None)

# A store key is the organisation's own id (the default graph) or "<org id>--g<12 hex digits>" (any other graph).
# Every organisation's store key equals its id, so a run can be checked against its own organisation.
_GRAPH_SUFFIX = re.compile(r"^--g[0-9a-f]{12}$")


def key_belongs_to_org(store_key: str, org_id: str) -> bool:
    """True when store_key is one of org_id's own stores. An empty org or key never matches."""
    store_key, org_id = (store_key or "").strip(), (org_id or "").strip()
    if not store_key or not org_id:
        return False
    if store_key == org_id:
        return True
    return store_key.startswith(org_id) and bool(_GRAPH_SUFFIX.match(store_key[len(org_id) :]))
