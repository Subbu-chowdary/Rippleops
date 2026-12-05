"""Connector credentials never leave the ingest service over HTTP.

Before this, any signed-in person, even a read-only viewer, could list connectors through the gateway and read the
stored auth headers and bot credentials. The registry keeps the real values (syncing needs them); every HTTP response
that carries a connector goes through redact_secrets.
"""

from __future__ import annotations

import json

from rippleops_ingest.connectors import REDACTED, get_connector, redact_secrets
from tests.test_http_auth import _request, ingest_server  # noqa: F401  (pytest fixture)

SVC = {"X-RippleOps-Service-Token": "ingest-svc", "X-RippleOps-Org": "org-r"}
HEADER_VALUE = "Bearer live-value-123"
BOT_VALUE = "xoxb-live-value-456"


def _register(addr: str) -> dict:
    status, body = _request(
        addr,
        "POST",
        "/v1/connectors",
        {
            "app_id": "slack-ops",
            "name": "Slack ops",
            "kind": "slack",
            "auth_headers": {"Authorization": HEADER_VALUE},
            "bot_token": BOT_VALUE,
            "secret_ref": "vault:slack-ops",
            "channel_id": "C123",
        },
        headers=SVC,
    )
    assert status == 200, body
    return body


def _no_live_values(body: dict) -> None:
    text = json.dumps(body)
    assert HEADER_VALUE not in text
    assert BOT_VALUE not in text


def test_register_response_is_redacted(ingest_server):  # noqa: F811
    body = _register(ingest_server)
    _no_live_values(body)
    meta = body["connector"]["metadata"]
    assert meta["auth_headers"] == {"Authorization": REDACTED}  # the header name stays visible
    assert meta["bot_token"] == REDACTED
    assert meta["secret_ref"] == "vault:slack-ops"  # a reference is not a credential
    assert meta["channel_id"] == "C123"


def test_list_and_get_are_redacted_but_the_registry_keeps_values(ingest_server):  # noqa: F811
    _register(ingest_server)
    status, listed = _request(ingest_server, "GET", "/v1/connectors", headers=SVC)
    assert status == 200 and listed["connectors"]
    _no_live_values(listed)
    status, one = _request(ingest_server, "GET", "/v1/connectors/slack-ops", headers=SVC)
    assert status == 200
    _no_live_values(one)
    stored = get_connector("slack-ops", "org-r")
    assert stored["metadata"]["bot_token"] == BOT_VALUE  # syncing still has what it needs
    assert stored["metadata"]["auth_headers"]["Authorization"] == HEADER_VALUE


def test_redact_secrets_walks_nested_results():
    result = {
        "status": "ok",
        "connector": {"metadata": {"api_key": "k1", "nested": [{"client_secret": "s1", "label": "x"}]}},
        "password": "",
        "api_token_ref": "vault:a",
    }
    out = redact_secrets(result)
    assert out["connector"]["metadata"]["api_key"] == REDACTED
    assert out["connector"]["metadata"]["nested"][0]["client_secret"] == REDACTED
    assert out["connector"]["metadata"]["nested"][0]["label"] == "x"
    assert out["password"] == ""  # nothing to hide
    assert out["api_token_ref"] == "vault:a"
    assert result["connector"]["metadata"]["api_key"] == "k1", "the input must not be changed"
