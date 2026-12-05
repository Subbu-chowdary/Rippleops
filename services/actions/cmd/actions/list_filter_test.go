package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func sample() []proposal {
	mk := func(id, machine, who, status, day string) proposal {
		return proposal{ID: id, MachineCode: machine, Assignee: who, Status: status, Description: "task " + id, CreatedAt: day + "T09:00:00Z", ExternalID: ""}
	}
	return []proposal{
		mk("p1", "LINE3-COMP", "Ravi", statusSucceeded, "2026-12-01"),
		mk("p2", "PUMP-7", "Meena", statusFailed, "2026-12-02"),
		mk("p3", "LINE3-COMP", "Meena", statusProposed, "2026-12-03"),
		mk("p4", "PUMP-7", "Ravi", statusUnknownOutcome, "2026-12-04"),
		mk("p5", "BOILER-2", "Arjun", statusExecuting, "2026-12-05"),
	}
}

func query(t *testing.T, raw string) listQuery {
	t.Helper()
	v, _ := url.ParseQuery(raw)
	q, err := parseListQuery(v)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return q
}

func ids(r listResult) []string {
	out := []string{}
	for _, p := range r.Proposals {
		out = append(out, p.ID)
	}
	return out
}

func TestTheListFiltersBySearchMachinePersonDateAndGroup(t *testing.T) {
	all := sample()
	cases := []struct {
		raw  string
		want []string
	}{
		{"", []string{"p5", "p4", "p3", "p2", "p1"}},
		{"machine=pump-7", []string{"p4", "p2"}},
		{"assignee=Meena", []string{"p3", "p2"}},
		{"group=attention", []string{"p4", "p2"}},
		{"group=awaiting", []string{"p5", "p3"}},
		{"group=done", []string{"p1"}},
		{"from=2026-12-02&to=2026-12-04", []string{"p4", "p3", "p2"}},
		{"to=2026-12-01", []string{"p1"}},
		{"q=BOILER", []string{"p5"}},
		{"q=task p3", []string{"p3"}},
		{"machine=PUMP-7&assignee=Ravi&group=attention", []string{"p4"}},
		{"machine=NOPE", []string{}},
	}
	for _, c := range cases {
		got := ids(filterProposals(all, query(t, c.raw)))
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%q: got %v, want %v", c.raw, got, c.want)
		}
	}
}

func TestTheCountsIgnoreTheGroupSoTheTabsStayHonest(t *testing.T) {
	r := filterProposals(sample(), query(t, "machine=PUMP-7&group=done"))
	if r.Total != 0 {
		t.Fatalf("no pump order is done, total = %d", r.Total)
	}
	if r.Counts["all"] != 2 || r.Counts["attention"] != 2 || r.Counts["done"] != 0 {
		t.Fatalf("counts should describe the machine's orders in every group: %v", r.Counts)
	}
	all := filterProposals(sample(), query(t, ""))
	if fmt.Sprint(all.Machines) != "[BOILER-2 LINE3-COMP PUMP-7]" || fmt.Sprint(all.Assignees) != "[Arjun Meena Ravi]" {
		t.Fatalf("filter choices: %v %v", all.Machines, all.Assignees)
	}
}

func TestPagingWalksEveryProposalOnceInOrder(t *testing.T) {
	var many []proposal
	for i := 0; i < 23; i++ {
		many = append(many, proposal{ID: fmt.Sprintf("p%02d", i), MachineCode: "M", CreatedAt: fmt.Sprintf("2026-11-%02dT10:00:00Z", 1+i%9)})
	}
	seen := map[string]bool{}
	cursor, pages := "", 0
	for {
		raw := "limit=10"
		if cursor != "" {
			raw += "&before=" + url.QueryEscape(cursor)
		}
		r := filterProposals(many, query(t, raw))
		if r.Total != 23 {
			t.Fatalf("total is the whole match, got %d", r.Total)
		}
		for _, p := range r.Proposals {
			if seen[p.ID] {
				t.Fatalf("%s came twice", p.ID)
			}
			seen[p.ID] = true
		}
		pages++
		if r.NextBefore == "" {
			break
		}
		cursor = r.NextBefore
	}
	if len(seen) != 23 || pages != 3 {
		t.Fatalf("saw %d in %d pages", len(seen), pages)
	}
}

func TestBadQueriesAreRefusedWithAReason(t *testing.T) {
	for _, raw := range []string{"group=weird", "from=yesterday", "to=2026-13", "limit=0", "limit=abc", "before=nonsense"} {
		v, _ := url.ParseQuery(raw)
		if _, err := parseListQuery(v); err == nil {
			t.Errorf("%q should be refused", raw)
		}
	}
	if q := query(t, "limit=5000"); q.Limit != maxListLimit {
		t.Fatalf("limit is capped at %d, got %d", maxListLimit, q.Limit)
	}
}

// Filters narrow what a caller may see; they never widen it. A worker still sees only their own, and another
// organisation's proposals never appear whatever is asked for.
func TestFiltersNeverWidenWhatACallerMaySee(t *testing.T) {
	const svc = "svc-test"
	srv := NewServer("http://127.0.0.1:1", svc, "jwt-test", slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	h := srv.Handler()
	send := func(method, path, org, user string, ownOnly bool, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set(authz.HeaderServiceToken, svc)
		req.Header.Set(authz.HeaderOrgID, org)
		if user != "" {
			req.Header.Set(authz.HeaderUserID, user)
		}
		if ownOnly {
			req.Header.Set(headerOwnOnly, "1")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	for _, c := range []struct{ org, user, machine string }{{"org-a", "u-ravi", "PUMP-7"}, {"org-a", "u-sita", "PUMP-7"}, {"org-b", "u-x", "PUMP-7"}} {
		if rr := send("POST", "/v1/actions/propose", c.org, c.user, false, map[string]any{"machine_code": c.machine, "assignee": "Ravi", "due": "today"}); rr.Code != 200 {
			t.Fatalf("propose: %d %s", rr.Code, rr.Body.String())
		}
	}
	list := func(org, user string, ownOnly bool, qs string) listResult {
		rr := send("GET", "/v1/actions/proposals?"+qs, org, user, ownOnly, nil)
		if rr.Code != 200 {
			t.Fatalf("list %q: %d %s", qs, rr.Code, rr.Body.String())
		}
		var out listResult
		_ = json.Unmarshal(rr.Body.Bytes(), &out)
		return out
	}
	if r := list("org-a", "u-ravi", true, "machine=PUMP-7&assignee=Ravi"); r.Total != 1 || r.Proposals[0].ProposedBy != "u-ravi" {
		t.Fatalf("a worker's filtered list is still only their own: %+v", r)
	}
	if r := list("org-a", "u-ravi", true, ""); len(r.Machines) != 1 || r.Counts["all"] != 1 {
		t.Fatalf("the filter choices and counts are also only theirs: %+v", r)
	}
	if r := list("org-a", "u-manager", false, "machine=PUMP-7"); r.Total != 2 {
		t.Fatalf("a manager sees both of the organisation's: %d", r.Total)
	}
	if r := list("org-b", "u-x", false, ""); r.Total != 1 {
		t.Fatalf("another organisation sees only its own: %d", r.Total)
	}
	if rr := send("GET", "/v1/actions/proposals?group=bogus", "org-a", "u-manager", false, nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("a bad filter is refused: %d", rr.Code)
	}
}
