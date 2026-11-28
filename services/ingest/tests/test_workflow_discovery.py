from rippleops_ingest.workflow_discovery import discover_from_events


def test_discover_candidate_workflow():
    events = [
        {"entity_id": "INC-1", "status": "Open", "ts": "1"},
        {"entity_id": "INC-1", "status": "Assigned", "ts": "2"},
        {"entity_id": "INC-1", "status": "Escalated", "ts": "3"},
        {"entity_id": "INC-1", "status": "Resolved", "ts": "4"},
        {"entity_id": "INC-2", "status": "Open", "ts": "1"},
        {"entity_id": "INC-2", "status": "Assigned", "ts": "2"},
        {"entity_id": "INC-2", "status": "Resolved", "ts": "3"},
    ]
    out = discover_from_events(events)
    assert out["status"] == "ok"
    assert out["lifecycle"] == "candidate"
    assert out["workflows"][0]["properties"]["lifecycle"] == "candidate"
    assert len(out["steps"]) >= 3
    assert any(e["type"] == "HAS_STEP" for e in out["edges"])


def test_empty_events():
    assert discover_from_events([])["status"] == "empty"
