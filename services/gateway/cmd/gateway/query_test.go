package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestWithQueryKeepsFiltersAndCursors(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/actions/proposals?machine=PUMP-7&before=2026-12-01T09%3A00%3A00Z%7Cp1", nil)
	got := withQuery("http://actions/v1/actions/proposals", r)
	if got != "http://actions/v1/actions/proposals?machine=PUMP-7&before=2026-12-01T09%3A00%3A00Z%7Cp1" {
		t.Fatalf("the query must arrive as sent, got %s", got)
	}
	if got := withQuery("http://actions/x", httptest.NewRequest("GET", "/api/x", nil)); got != "http://actions/x" {
		t.Fatalf("no query, no question mark: %s", got)
	}
}

// The proposals route names its target by hand, which is where the query string was once dropped.
func TestTheProposalsRouteKeepsItsQuery(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `withQuery(actionsURL+"/v1/actions/proposals", r)`) {
		t.Fatal("GET /api/actions/proposals must forward its query string")
	}
}
