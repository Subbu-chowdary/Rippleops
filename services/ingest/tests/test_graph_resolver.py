"""The resolver joins extracted codes to the ids the graph already holds, and never blocks ingest."""

import httpx

from rippleops_ingest import graph_resolver


def test_codes_map_to_existing_ids_and_misses_fall_back(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EXTRACT_RESOLVE", "on")
    seen = []

    def handler(request: httpx.Request) -> httpx.Response:
        code = request.url.params["id"]
        seen.append((code, request.headers.get("X-RippleOps-Org")))
        if code == "SEAL-DV-22":
            return httpx.Response(200, json={"node": {"id": "part-seal-dv", "labels": ["Part"]}})
        if code == "B-14":
            return httpx.Response(200, json={"node": {"id": "machine-oops", "labels": ["Machine"]}})
        if code == "BOOM":
            raise httpx.ConnectError("down")
        return httpx.Response(404, text="not found")

    real = httpx.Client
    monkeypatch.setattr(httpx, "Client", lambda **kw: real(transport=httpx.MockTransport(handler), **kw))
    resolve = graph_resolver.make_graph_resolver("http://graph", {"X-RippleOps-Org": "org-a"})
    assert resolve("Part", "SEAL-DV-22") == "part-seal-dv"
    assert resolve("Part", "SEAL-DV-22") == "part-seal-dv"  # cached
    assert resolve("Bin", "B-14") is None  # a different kind is not a match
    assert resolve("Part", "NEW-1") is None
    assert resolve("Machine", "BOOM") is None  # the graph being down never stops ingest
    assert resolve("Person", "Ravi") is None  # names are not looked up
    assert [c for c, _ in seen].count("SEAL-DV-22") == 1
    assert all(org == "org-a" for _, org in seen)


def test_off_means_no_lookups(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EXTRACT_RESOLVE", "off")
    assert graph_resolver.make_graph_resolver("http://graph", {}) is None
