import httpx
import pytest

from rippleops_ingest import confluence_sync as cs


def test_cql_with_and_without_watermark():
    assert cs.build_cql("OPS", "2026-11-01T12:00:00Z") == 'type = page AND space = "OPS" AND lastmodified >= "2026-11-01 12:00" order by lastmodified asc'
    assert 'lastmodified >= "now(-30d)"' in cs.build_cql("OPS", None)
    assert 'lastmodified >= "now(-30d)"' in cs.build_cql("", "not a date")


def test_cql_refuses_a_space_that_could_inject_clauses():
    for bad in ['OPS" OR space = "SECRET', "OPS OR 1=1", 'a"b', "x" * 65]:
        with pytest.raises(ValueError):
            cs.build_cql(bad, None)


def test_storage_format_becomes_readable_text():
    html = (
        "<h1>Compressor seal</h1><p>Replace the <strong>discharge</strong> valve seal.</p>"
        "<ul><li>Isolate the line</li><li>Bleed pressure</li></ul>"
        "<table><tr><th>Part</th><td>SEAL-DV-22</td></tr></table>"
        "<script>alert(1)</script><style>p{}</style>"
        '<ac:structured-macro ac:name="info"><ac:rich-text-body><p>Wear gloves &amp; goggles</p></ac:rich-text-body></ac:structured-macro>'
    )
    text = cs.storage_to_text(html)
    assert "Replace the discharge valve seal." in text
    assert "Isolate the line" in text and "Bleed pressure" in text
    assert "Part |" in text and "SEAL-DV-22" in text
    assert "alert(1)" not in text and "p{}" not in text
    assert "Wear gloves & goggles" in text
    assert cs.storage_to_text("") == "" and len(cs.storage_to_text("<p>" + "x" * 300_000)) == cs.MAX_TEXT


def test_page_to_text_and_url():
    page = {"id": "42", "title": "Seal SOP", "space": {"key": "OPS", "name": "Operations"}, "version": {"when": "2026-11-28T10:00:00.000Z"},
            "body": {"storage": {"value": "<p>Step 1</p>"}}, "_links": {"webui": "/spaces/OPS/pages/42/Seal+SOP"}}
    title, text = cs.page_to_text(page)
    assert title == "Seal SOP" and "Space: Operations" in text and "Step 1" in text
    assert cs._page_url("https://x.atlassian.net/", page) == "https://x.atlassian.net/wiki/spaces/OPS/pages/42/Seal+SOP"
    assert cs._page_url("https://x.atlassian.net", {"id": "7"}).endswith("pageId=7")


def _client_for(handler):
    def factory(base, email, token):
        return httpx.Client(base_url=base, transport=httpx.MockTransport(handler), headers={"Authorization": cs._auth_header(email, token)})
    return factory


def test_sync_indexes_pages_and_advances_the_watermark(monkeypatch):
    seen = {}

    def handler(req: httpx.Request) -> httpx.Response:
        seen["auth"], seen["path"], seen["cql"] = req.headers["authorization"], req.url.path, req.url.params["cql"]
        return httpx.Response(200, json={"results": [
            {"id": "1", "title": "A", "version": {"when": "2026-11-27T09:00:00.000Z"}, "body": {"storage": {"value": "<p>one</p>"}}, "space": {"key": "OPS"}},
            {"id": "2", "title": "B", "version": {"when": "2026-11-28T09:00:00.000Z"}, "body": {"storage": {"value": "<p>two</p>"}}, "space": {"key": "OPS"}},
            {"title": "no id is skipped"},
        ]})

    docs, cursors, updates = [], [], []
    monkeypatch.setattr(cs, "ingest_text_document", lambda **kw: docs.append(kw) or {"chunks": 2})
    monkeypatch.setattr(cs, "upsert_source_object", lambda **kw: None)
    monkeypatch.setattr(cs, "set_cursor", lambda cid, token, watermark=None, stream="default": cursors.append(token))
    monkeypatch.setattr("rippleops_ingest.connectors.update_connector", lambda cid, patch, org_id=None: updates.append(patch))
    conn = {"id": "c1", "metadata": {"base_url": "https://x.atlassian.net", "email": "a@b.example", "space": "OPS", "api_token": "tok"}}
    stats = cs.sync_confluence(conn, "org-a", client_factory=_client_for(handler))

    assert seen["path"] == "/wiki/rest/api/content/search" and seen["auth"].startswith("Basic ") and 'space = "OPS"' in seen["cql"]
    assert stats["docs"] == 2 and stats["chunks"] == 4 and stats["cursor"] == "2026-11-28T09:00:00.000Z"
    assert [d["title"] for d in docs] == ["A", "B"] and docs[0]["metadata"]["source"] == "confluence"
    assert cursors == ["2026-11-28T09:00:00.000Z"] and updates[0]["metadata"]["cursor_token"] == "2026-11-28T09:00:00.000Z"


def test_sync_refuses_missing_settings_and_surfaces_api_errors(monkeypatch):
    with pytest.raises(ValueError):
        cs.sync_confluence({"id": "c", "metadata": {"base_url": "https://x"}}, "o")
    with pytest.raises(ValueError):
        cs.sync_confluence({"id": "c", "metadata": {"base_url": "ftp://x", "email": "a@b.c", "api_token": "t"}}, "o")
    monkeypatch.setattr(cs, "ingest_text_document", lambda **kw: pytest.fail("nothing should be indexed"))
    conn = {"id": "c", "metadata": {"base_url": "https://x.atlassian.net", "email": "a@b.c", "api_token": "t"}}
    with pytest.raises(httpx.HTTPStatusError):
        cs.sync_confluence(conn, "o", client_factory=_client_for(lambda req: httpx.Response(401, json={})))


def test_token_comes_from_metadata_or_environment(monkeypatch):
    monkeypatch.setenv("RIPPLEOPS_SECRET_conf", "from-ref")
    monkeypatch.setenv("CONFLUENCE_API_TOKEN", "from-env")
    assert cs._resolve_token({"api_token": "direct"}) == "direct"
    assert cs._resolve_token({"secret_ref": "conf"}) == "from-ref"
    assert cs._resolve_token({}) == "from-env"
