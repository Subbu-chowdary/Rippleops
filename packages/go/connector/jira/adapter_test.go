package jira

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/connector"
)

func TestIssueText(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"key": "PAY-12",
		"fields": map[string]any{
			"summary": "Payments deploy failed",
			"description": map[string]any{
				"type": "doc",
				"content": []any{
					map[string]any{
						"type": "paragraph",
						"content": []any{
							map[string]any{"type": "text", "text": "Rollback required"},
						},
					},
				},
			},
			"status":  map[string]any{"name": "In Progress"},
			"updated": "2026-11-28T10:00:00.000+0000",
		},
	})
	title, text, err := IssueText(body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(title, "PAY-12") {
		t.Fatalf("title=%q", title)
	}
	if !strings.Contains(text, "Rollback required") {
		t.Fatalf("text missing body: %q", text)
	}
	if !strings.Contains(text, "Status: In Progress") {
		t.Fatalf("text missing status: %q", text)
	}
}

func TestBuildJQL(t *testing.T) {
	a := &Adapter{Project: "PAY"}
	jql := a.buildJQL(connector.Cursor{})
	if !strings.Contains(jql, `project = "PAY"`) {
		t.Fatalf("jql=%q", jql)
	}
	if !strings.Contains(jql, "ORDER BY updated ASC") {
		t.Fatalf("jql=%q", jql)
	}
	wm := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	jql2 := a.buildJQL(connector.Cursor{Watermark: wm})
	if !strings.Contains(jql2, `updated >= "2026/11/01 12:00"`) {
		t.Fatalf("jql2=%q", jql2)
	}
}
