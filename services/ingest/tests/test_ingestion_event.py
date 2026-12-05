"""The ingestion event boundary: validation, credentials kept out, originals kept, reports not treated as facts."""

import json

import pytest

from rippleops_ingest.ingestion_event import EventRejected, IngestionEvent, find_secret_key, ingest_event, render, store_raw


def _slack(**kw):
    base = dict(
        tenant_id="org-a", connection_id="conn-slack", provider="slack", source_type="message", source_record_id="m-1",
        source_timestamp="2026-12-05T10:30:00Z",
        payload={"channel_name": "#maintenance", "user_name": "Ravi", "text": "Ticket MT-9100: PUMP-3 bearing noise. Handled by Ravi."},
    )
    base.update(kw)
    return IngestionEvent(**base)


@pytest.fixture(autouse=True)
def _raw(monkeypatch, tmp_path):
    monkeypatch.setenv("RIPPLEOPS_RAW_PATH", str(tmp_path / "raw"))


def test_a_valid_event_passes_and_a_bad_one_says_why():
    _slack().validate()
    for bad, msg in [({"operation": "merge"}, "operation"), ({"scope": "all"}, "scope"), ({"tenant_id": ""}, "tenant_id"), ({"schema_version": 9}, "schema_version"), ({"payload": []}, "payload")]:
        with pytest.raises(EventRejected, match=msg):
            _slack(**bad).validate()


def test_credentials_in_a_payload_are_rejected_without_echoing_them():
    assert find_secret_key({"a": {"b": [{"api_token": "x-1"}]}}) == "a.b[0].api_token"
    assert find_secret_key({"secret_ref": "vault://x"}) is None, "a pointer to a stored credential is fine"
    with pytest.raises(EventRejected) as e:
        _slack(payload={"text": "hi", "access_token": "VALUE-THAT-MUST-NOT-LEAK"}).validate()
    assert "VALUE-THAT-MUST-NOT-LEAK" not in str(e.value)


def test_chat_is_a_report_and_tickets_are_records():
    assert _slack().evidence_kind == "reported"
    assert _slack(provider="jira", source_type="issue").evidence_kind == "recorded"


def test_each_provider_reads_into_text_and_unknown_ones_fall_back():
    title, text = render(_slack())
    assert "Ravi" in text and "#maintenance" in text and title.startswith("Slack #maintenance")
    t, x = render(IngestionEvent("o", "c", "crm", "account", "a-1", {"name": "Acme Foods", "tier": "gold", "notes": "x" * 120}))
    assert t == "Acme Foods" and "tier: gold" in x


def test_references_scope_keeps_metadata_and_a_link_not_the_content():
    e = _slack(scope="references", payload={"channel_name": "#maintenance", "text": "long private conversation", "permalink": "https://x.slack.com/p1"})
    _, text = render(e)
    assert "long private conversation" not in text and "https://x.slack.com/p1" in text


def test_the_original_is_kept_once_per_version():
    a = store_raw(_slack())
    b = store_raw(_slack())
    assert a == b and json.loads(a.read_text())["payload"]["user_name"] == "Ravi"
    assert store_raw(_slack(payload={"text": "edited"})) != a


def test_ingest_sends_the_record_through_the_one_pipeline_with_its_evidence_kind():
    seen = {}
    out = ingest_event(_slack(), ingest=lambda **k: seen.update(k) or {"status": "ok", "chunks": 1})
    assert seen["connector_id"] == "conn-slack" and seen["org_id"] == "org-a" and seen["metadata"]["evidence_kind"] == "reported"
    assert "MT-9100" in seen["text"] and out["evidence_kind"] == "reported"


def test_a_delete_is_recorded_not_pretended():
    out = ingest_event(_slack(operation="delete"), ingest=lambda **k: pytest.fail("a delete must not ingest"))
    assert out["status"] == "recorded" and out["operation"] == "delete"


def test_relationships_from_a_report_carry_that_on_the_edge(monkeypatch):
    import httpx

    monkeypatch.setenv("RIPPLEOPS_EMBEDDING_MODE", "mock")
    sent = {}

    def fake_post(url, **kw):
        if str(url).endswith("/v1/ingest/batch"):
            sent["body"] = json.loads(kw["content"]) if "content" in kw else kw["json"]
        return httpx.Response(200, json={"status": "ok"}, request=httpx.Request("POST", url))

    monkeypatch.setattr(httpx, "post", fake_post)
    ingest_event(_slack())
    typed = [e for e in sent["body"]["edges"] if e["type"] in {"REPORTED_ON", "HANDLED_BY"}]
    assert typed and all(e["properties"].get("evidence_kind") == "reported" for e in typed)
    mentions = [e for e in sent["body"]["edges"] if e["type"] == "MENTIONS"]
    assert mentions and all("evidence_kind" not in e.get("properties", {}) for e in mentions)
