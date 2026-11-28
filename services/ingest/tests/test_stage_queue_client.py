from rippleops_ingest.control_plane import idempotency_key
from rippleops_ingest.stage_worker import HANDLERS, _handle_fetch


def test_idempotency_key_stable():
    a = idempotency_key("org", "jira-1", "PAY-1", "v1", "connector-fetch")
    b = idempotency_key("org", "jira-1", "PAY-1", "v1", "connector-fetch")
    assert a == b
    assert a.endswith("|connector-fetch")


def test_fetch_handler_acks():
    out = _handle_fetch(
        {"id": 1, "external_id": "PAY-1", "payload": {"provider": "jira"}}
    )
    assert out["acked"] is True
    assert out["external_id"] == "PAY-1"
    assert "connector-fetch" in HANDLERS
