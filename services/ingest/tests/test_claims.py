from rippleops_ingest.claims import (
    detect_contradictions,
    extract_claims,
    flatten_claim_batch,
    list_contradiction_groups,
)


def test_extract_owns_claim():
    items = extract_claims("Ravi owns the Payments service.", "chunk-1", doc_id="doc-1")
    assert items
    claim = items[0]["claim"]
    assert claim["labels"] == ["Claim"]
    assert claim["properties"]["predicate"] in ("OWNS", "OWNED_BY")
    assert "Payments" in claim["properties"]["object"] or "Payments" in claim["properties"]["text"]


def test_flatten_dedupes():
    a = extract_claims("Identity depends on Payments API.", "c1")
    b = extract_claims("Identity depends on Payments API.", "c1")
    claims, edges = flatten_claim_batch(a + b)
    assert len(claims) == 1
    assert any(e["type"] == "SUPPORTS" for e in edges)


def test_detect_contradictions_dual_live():
    claims = [
        {
            "id": "a",
            "properties": {"subject": "Pump A", "predicate": "REQUIRES", "object": "oil X"},
        },
        {
            "id": "b",
            "properties": {"subject": "Pump A", "predicate": "REQUIRES", "object": "oil Y"},
        },
    ]
    edges = detect_contradictions(claims)
    assert any(e["type"] == "CONTRADICTS" for e in edges)
    groups = list_contradiction_groups(claims, edges)
    assert len(groups) == 1
    assert groups[0]["status"] == "unresolved"


def test_a_claim_records_when_it_was_first_seen():
    items = extract_claims("The discharge flange must be torqued to 52 Nm before restart.", "chunk-1", doc_id="doc-a")
    assert items
    seen = items[0]["claim"]["properties"]["observed_at"]
    assert len(seen) == 20 and seen.endswith("Z"), seen
