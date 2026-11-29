import hashlib
import hmac

from rippleops_ingest.webhooks import verify_github


def test_verify_github_ok(monkeypatch):
    secret = "whsec"
    monkeypatch.setenv("GITHUB_WEBHOOK_SECRET", secret)
    body = b'{"zen":"ok"}'
    sig = "sha256=" + hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()
    verify_github({"X-Hub-Signature-256": sig}, body)


def test_verify_github_bad(monkeypatch):
    monkeypatch.setenv("GITHUB_WEBHOOK_SECRET", "whsec")
    try:
        verify_github({"X-Hub-Signature-256": "sha256=dead"}, b"{}")
        assert False, "expected ValueError"
    except ValueError:
        pass
