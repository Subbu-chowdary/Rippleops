from rippleops_ingest.jira_sync import _build_jql, _flatten_adf, issue_to_text


def test_build_jql_project_and_watermark():
    jql = _build_jql("PAY", "2026-11-01T12:00:00Z")
    assert 'project = "PAY"' in jql
    assert 'updated >= "2026/11/01 12:00"' in jql
    assert jql.endswith("ORDER BY updated ASC")


def test_issue_to_text_adf():
    issue = {
        "key": "PAY-1",
        "fields": {
            "summary": "Outage",
            "description": {
                "type": "doc",
                "content": [
                    {
                        "type": "paragraph",
                        "content": [{"type": "text", "text": "Restart payments"}],
                    }
                ],
            },
            "status": {"name": "Open"},
            "updated": "2026-11-28T10:00:00.000+0000",
        },
    }
    title, text = issue_to_text(issue)
    assert "PAY-1" in title
    assert "Restart payments" in text
    assert "Status: Open" in text


def test_flatten_plain_string():
    assert _flatten_adf("hello") == "hello"
