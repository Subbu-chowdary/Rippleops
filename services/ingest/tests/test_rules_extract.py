"""Rule-based extraction: entities and typed relationships with no language model."""

from rippleops_ingest.llm_extract import llm_extract_chunk
from rippleops_ingest.rules_extract import extract_rules


def _edges(ex):
    return {(e["from"], e["type"], e["to"]) for e in ex.edges if e["type"] != "MENTIONS"}


def test_a_ticket_entry_becomes_typed_relationships():
    ex = extract_rules(
        "Ticket MT-2001: PUMP-9 bearing noise on the drive end. Resolved by replacing bearing BRG-6305. Handled by Meena.",
        "c1",
    )
    ids = {e["id"] for e in ex.entities}
    assert {"MT-2001", "machine-pump-9", "part-brg-6305", "fault-bearing-noise", "person-meena"} <= ids
    edges = _edges(ex)
    assert ("MT-2001", "REPORTED_ON", "machine-pump-9") in edges
    assert ("MT-2001", "OF_TYPE", "fault-bearing-noise") in edges
    # A log entry spans sentences: the part it replaced and who handled it belong to the same ticket.
    assert ("MT-2001", "USES_PART", "part-brg-6305") in edges
    assert ("MT-2001", "HANDLED_BY", "person-meena") in edges
    assert all(e["properties"].get("extracted_by") == "rules" for e in ex.edges if e["type"] != "MENTIONS")


def test_one_sentence_links_ticket_part_and_person():
    ex = extract_rules("MT-2002 on PUMP-9: replaced seal SEAL-MS-40, handled by Ravi Kumar.", "c2")
    edges = _edges(ex)
    assert ("MT-2002", "USES_PART", "part-seal-ms-40") in edges
    assert ("MT-2002", "HANDLED_BY", "person-ravi-kumar") in edges


def test_stock_and_line_relationships_with_quantity():
    ex = extract_rules("Spare FILTER-A9 stocked in bin B-21, quantity 7. Mixer MIXER-2 runs on Line 4.", "c3")
    stock = [e for e in ex.edges if e["type"] == "STOCKED_IN"]
    assert len(stock) == 1 and stock[0]["from"] == "part-filter-a9" and stock[0]["to"] == "bin-b21"
    assert stock[0]["properties"]["qty"] == 7
    assert ("machine-mixer-2", "ON_LINE", "line-4") in _edges(ex)


def test_each_ticket_keeps_to_its_own_entry():
    ex = extract_rules("MT-10: PUMP-1 leak, handled by Ravi. MT-11: BOILER-3 overheating, handled by Arjun.", "c9")
    edges = _edges(ex)
    assert ("MT-10", "HANDLED_BY", "person-ravi") in edges and ("MT-11", "HANDLED_BY", "person-arjun") in edges
    assert ("MT-10", "HANDLED_BY", "person-arjun") not in edges and ("MT-11", "REPORTED_ON", "machine-pump-1") not in edges


def test_things_that_only_appear_together_are_not_linked():
    ex = extract_rules("Weekly notes: PUMP-3, SEAL-DV-30 and BOILER-1 were discussed with Arjun.", "c4")
    assert _edges(ex) == set(), "co-occurrence must not create relationships"
    assert {e["id"] for e in ex.entities} >= {"machine-pump-3", "part-seal-dv-30", "machine-boiler-1"}


def test_chat_people_from_emails_and_handles():
    ex = extract_rules("@kiran please check, cc meena.r@plant.example", "c5")
    people = {e["id"]: e["properties"] for e in ex.entities if e["labels"] == ["Person"]}
    assert people["person-kiran"]["handle"] == "@kiran"
    assert any(p.get("email") == "meena.r@plant.example" for p in people.values())


def test_codes_resolve_to_the_ids_the_graph_already_uses():
    known = {("Part", "SEAL-DV-22"): "part-seal-dv", ("Machine", "LINE3-COMP"): "machine-l3-comp"}
    ex = extract_rules("MT-3000: LINE3-COMP pressure drop, replaced SEAL-DV-22.", "c6", lambda k, c: known.get((k, c)))
    edges = _edges(ex)
    assert ("MT-3000", "REPORTED_ON", "machine-l3-comp") in edges
    assert ("MT-3000", "USES_PART", "part-seal-dv") in edges


def test_extra_code_prefixes_from_the_environment(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_EXTRACT_PART_PREFIXES", "IMP")
    ex = extract_rules("MT-4000: replaced impeller IMP-77 on PUMP-2.", "c7")
    assert ("MT-4000", "USES_PART", "part-imp-77") in _edges(ex)


def test_rules_is_the_default_even_with_a_key(monkeypatch):
    monkeypatch.setenv("GEMINI_API_KEY", "set-but-unused")
    monkeypatch.delenv("RIPPLEOPS_EXTRACT_MODE", raising=False)
    out = llm_extract_chunk("MT-5000 on PUMP-1, oil leak.", "c8")
    assert out["mode"] == "rules"
    assert any(e["type"] == "REPORTED_ON" for e in out["edges"])


def test_the_keyword_gate_can_be_turned_off(monkeypatch):
    from rippleops_ingest.relevance import chunk_is_relevant

    text = "Annual leave requests go to the shift supervisor at least two weeks before the planned dates, in writing."
    assert not chunk_is_relevant(text)
    monkeypatch.setenv("RIPPLEOPS_RELEVANCE_GATE", "off")
    assert chunk_is_relevant(text)
