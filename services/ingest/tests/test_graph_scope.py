"""A request's graph (store key) must reach the graph service, and must never leak between requests."""
from concurrent.futures import ThreadPoolExecutor

from rippleops_ingest import staged_pipeline as sp


def test_headers_carry_the_store_key_only_when_set(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "tok")
    assert "X-RippleOps-Store-Key" not in sp._headers("org-a")
    token = sp.STORE_KEY.set("org-a--g0123456789ab")
    try:
        h = sp._headers("org-a")
        assert h["X-RippleOps-Store-Key"] == "org-a--g0123456789ab"
        assert h["X-RippleOps-Org"] == "org-a"
        assert h["X-RippleOps-Service-Token"] == "tok"
    finally:
        sp.STORE_KEY.reset(token)
    assert "X-RippleOps-Store-Key" not in sp._headers("org-a")


def test_store_key_does_not_leak_between_concurrent_requests():
    seen = {}

    def request(name, key):
        sp.STORE_KEY.set(key)
        # Another thread sets a different value in between; this thread must still see its own.
        for _ in range(1000):
            if sp.STORE_KEY.get() != key:
                seen[name] = "leaked"
                return
        seen[name] = sp.STORE_KEY.get()

    with ThreadPoolExecutor(max_workers=4) as pool:
        list(pool.map(lambda a: request(*a), [("a", "org--g1"), ("b", "org--g2"), ("c", None), ("d", "org--g3")]))
    assert seen == {"a": "org--g1", "b": "org--g2", "c": None, "d": "org--g3"}
