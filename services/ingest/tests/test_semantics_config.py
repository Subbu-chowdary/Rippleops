"""Organisation semantics: validation, use by the extractor, per-organisation storage and the HTTP routes."""

import json
import time
from http.client import HTTPConnection
from http.server import ThreadingHTTPServer
from threading import Thread

import pytest

from rippleops_ingest import semantics_config as sc
from rippleops_ingest.rules_extract import extract_rules


@pytest.fixture(autouse=True)
def _store(monkeypatch, tmp_path):
    monkeypatch.setenv("RIPPLEOPS_SEMANTICS_PATH", str(tmp_path / "semantics"))


GOOD = {
    "part_prefixes": ["imp", "GSK"],
    "machine_prefixes": ["KILN"],
    "entities": [{"kind": "Supplier", "pattern": "SUP-[0-9]{3,6}", "id_prefix": "supplier"}],
}


def test_a_good_config_is_cleaned():
    sem = sc.validate(GOOD)
    assert sem.part_prefixes == ["IMP", "GSK"] and sem.machine_prefixes == ["KILN"]
    assert [e.kind for e in sem.entities] == ["Supplier"]


@pytest.mark.parametrize(
    "bad,why",
    [
        ({"part_prefixes": ["x"]}, "prefix"),
        ({"part_prefixes": "IMP"}, "list"),
        ({"entities": [{"kind": "supplier", "pattern": "SUP-[0-9]+"}]}, "kind"),
        ({"entities": [{"kind": "Part", "pattern": "P-[0-9]+"}]}, "built-in"),
        ({"entities": [{"kind": "Supplier", "pattern": "(a+)+$"}]}, "pattern"),
        ({"entities": [{"kind": "Supplier", "pattern": "a|b"}]}, "pattern"),
        ({"entities": [{"kind": "Supplier", "pattern": "[0-9]*"}]}, "empty"),
        ({"entities": [{"kind": "Supplier", "pattern": "x" * 81}]}, "pattern"),
        ({"entities": [{"kind": "Supplier", "pattern": "S[0-9]"}, {"kind": "Supplier", "pattern": "T[0-9]"}]}, "twice"),
        ({"entities": [{"kind": "Supplier", "pattern": "S[0-9]", "id_prefix": "Bad Prefix"}]}, "id_prefix"),
    ],
)
def test_bad_input_is_refused_with_a_reason(bad, why):
    with pytest.raises(sc.SemanticsError, match=why):
        sc.validate(bad)


def test_a_pattern_cannot_make_extraction_slow():
    # Three open-ended repeats are cubic on text that almost matches, so they are refused.
    with pytest.raises(sc.SemanticsError, match="open-ended"):
        sc.validate({"entities": [{"kind": "Thing", "pattern": "[a-z]+[a-z]+[a-z]+"}]})
    # Two are allowed, and stay fast on the worst input (a long run that fails at the very end).
    for p in ["[a-z]+[a-z]+", "\\w+\\w+", "[A-Z]{2}[0-9]+[a-z]*"]:
        sem = sc.validate({"entities": [{"kind": "Thing", "pattern": p}]})
        start = time.time()
        extract_rules(("a" * 790) + "1", "c", None, sem)
        assert time.time() - start < 1.0, p


def test_the_extractor_uses_the_organisations_prefixes_and_types():
    sem = sc.validate(GOOD)
    ex = extract_rules("MT-8000: KILN-2 failed. Replaced gasket GSK-14 from SUP-1204 and impeller IMP-9.", "c1", None, sem)
    ids = {e["id"] for e in ex.entities}
    assert {"machine-kiln-2", "part-gsk-14", "part-imp-9", "supplier-sup-1204"} <= ids
    sup = next(e for e in ex.entities if e["id"] == "supplier-sup-1204")
    assert sup["labels"] == ["Supplier"] and sup["properties"]["code"] == "SUP-1204"
    # Without the organisation's settings those codes are not recognised: the settings are what teaches it.
    plain = {e["id"] for e in extract_rules("KILN-2 failed. Replaced GSK-14 from SUP-1204.", "c2").entities}
    assert not ({"machine-kiln-2", "part-gsk-14", "supplier-sup-1204"} & plain)


def test_each_organisation_has_its_own(tmp_path):
    sc.save("org-a", sc.validate(GOOD))
    assert [e.kind for e in sc.load("org-a").entities] == ["Supplier"]
    assert sc.load("org-b").entities == [], "another organisation sees none of it"
    assert sc.load(None).entities == []
    (tmp_path / "semantics" / "org-c.json").write_text("{ not json")
    assert sc.load("org-c").entities == [], "a damaged file is ignored, never fatal"
    # An organisation id cannot escape the folder.
    sc.save("../../etc/x", sc.validate(GOOD))
    assert not any(p.parent != tmp_path / "semantics" for p in (tmp_path / "semantics").rglob("*.json"))


def test_the_routes_read_and_save_for_the_callers_organisation(monkeypatch, tmp_path):
    from rippleops_ingest.app import Handler

    monkeypatch.setenv("RIPPLEOPS_SERVICE_TOKEN", "svc")
    monkeypatch.setenv("RIPPLEOPS_ENV", "production")
    monkeypatch.setenv("RIPPLEOPS_CONNECTORS_PATH", str(tmp_path / "c"))
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    Thread(target=server.serve_forever, daemon=True).start()
    host, port = server.server_address[:2]

    def call(method, body=None, org="org-a", token="svc"):
        raw = json.dumps(body or {}).encode()
        h = {"Content-Type": "application/json", "Content-Length": str(len(raw)), "X-RippleOps-Org": org}
        if token:
            h["X-RippleOps-Service-Token"] = token
        c = HTTPConnection(host, port, timeout=5)
        c.request(method, "/v1/semantics", body=raw if method == "POST" else None, headers=h)
        r = c.getresponse()
        out = (r.status, json.loads(r.read().decode() or "{}"))
        c.close()
        return out

    try:
        assert call("GET", token=None)[0] == 401
        status, body = call("GET")
        assert status == 200 and body["config"]["entities"] == [] and body["builtin"]["entity_kinds"]
        assert call("POST", {"entities": [{"kind": "Supplier", "pattern": "(x+)+"}]})[0] == 400
        assert call("POST", GOOD, token=None)[0] == 401
        assert call("POST", GOOD)[0] == 200
        assert call("GET")[1]["config"]["entities"][0]["kind"] == "Supplier"
        assert call("GET", org="org-b")[1]["config"]["entities"] == []
    finally:
        server.shutdown()
