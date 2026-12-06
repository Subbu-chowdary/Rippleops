import pytest


@pytest.fixture(autouse=True)
def _no_graph_lookups(monkeypatch):
    """Extraction never asks a running graph service during tests; a test that needs resolution passes a resolver."""
    monkeypatch.setenv("RIPPLEOPS_EXTRACT_RESOLVE", "off")
