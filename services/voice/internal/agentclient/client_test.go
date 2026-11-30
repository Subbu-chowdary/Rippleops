package agentclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
)

func policyServer(t *testing.T, calls *atomic.Int32, status int, p agentpolicy.Policy) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer user-token" {
			http.Error(w, "no", 401)
			return
		}
		if status != 200 {
			http.Error(w, "x", status)
			return
		}
		_ = json.NewEncoder(w).Encode(p)
	}))
}

func TestPolicyIsFetchedWithTheUsersTokenAndCached(t *testing.T) {
	var calls atomic.Int32
	srv := policyServer(t, &calls, 200, agentpolicy.Policy{AgentID: "a1", Name: "Stores", Tools: []string{"check_inventory"}, StoreKey: "org-a"})
	defer srv.Close()
	r := NewResolver(srv.URL)
	for i := 0; i < 4; i++ {
		p, err := r.Policy(context.Background(), "user-token", "a1", "org-a")
		if err != nil || p.Name != "Stores" || !p.Allows("check_inventory") || p.Allows("propose_action") {
			t.Fatalf("%+v %v", p, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("four turns should cost one lookup, got %d", calls.Load())
	}
	// A different user's token must not reuse the first user's cached answer.
	if _, err := r.Policy(context.Background(), "other-token", "a1", "org-a"); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("another token: %v", err)
	}
}

func TestAnAgentOfAnotherGraphIsRefused(t *testing.T) {
	var calls atomic.Int32
	srv := policyServer(t, &calls, 200, agentpolicy.Policy{AgentID: "a1", Tools: []string{"search_knowledge"}, StoreKey: "org-a--g0123456789ab"})
	defer srv.Close()
	r := NewResolver(srv.URL)
	if _, err := r.Policy(context.Background(), "user-token", "a1", "org-a"); !errors.Is(err, ErrWrongGraph) {
		t.Fatalf("an agent built for one graph must not run against another: %v", err)
	}
	if _, err := r.Policy(context.Background(), "user-token", "a1", "org-a--g0123456789ab"); err != nil {
		t.Fatalf("the matching graph is fine: %v", err)
	}
}

func TestNotFoundAndOutageAreDifferent(t *testing.T) {
	var calls atomic.Int32
	nf := policyServer(t, &calls, 404, agentpolicy.Policy{})
	defer nf.Close()
	if _, err := NewResolver(nf.URL).Policy(context.Background(), "user-token", "a1", ""); !errors.Is(err, ErrNotAvailable) {
		t.Fatalf("404: %v", err)
	}
	down := policyServer(t, &calls, 500, agentpolicy.Policy{})
	defer down.Close()
	r := NewResolver(down.URL)
	for i := 0; i < 2; i++ {
		if _, err := r.Policy(context.Background(), "user-token", "a1", ""); err == nil || errors.Is(err, ErrNotAvailable) {
			t.Fatalf("an outage must be an error, not 'not available': %v", err)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("an outage must not be cached (calls=%d)", calls.Load())
	}
}

func TestMissingTokenOrAgentNeverCallsOut(t *testing.T) {
	var calls atomic.Int32
	srv := policyServer(t, &calls, 200, agentpolicy.Policy{AgentID: "a1"})
	defer srv.Close()
	r := NewResolver(srv.URL)
	if _, err := r.Policy(context.Background(), "", "a1", ""); !errors.Is(err, ErrNotAvailable) {
		t.Fatal(err)
	}
	if _, err := r.Policy(context.Background(), "user-token", "", ""); !errors.Is(err, ErrNotAvailable) {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal("no lookup without a token and an agent id")
	}
}

func TestRecordingNeverBlocksAndSendsTheServiceToken(t *testing.T) {
	got := make(chan Run, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(authz.HeaderServiceToken) != "svc" {
			http.Error(w, "no", 401)
			return
		}
		var run Run
		_ = json.NewDecoder(r.Body).Decode(&run)
		got <- run
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	rc := NewRecorder(srv.URL, "svc", nil)
	start := time.Now()
	rc.Record(Run{OrgID: "org-a", AgentID: "a1", Channel: "voice", Question: "q", Answer: "a", Outcome: "answered"})
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("Record must return immediately")
	}
	select {
	case run := <-got:
		if run.AgentID != "a1" || run.Channel != "voice" || run.Question != "q" {
			t.Fatalf("%+v", run)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the run never arrived")
	}
	// Unreachable or unconfigured recorders are silent no-ops.
	NewRecorder("http://127.0.0.1:1", "svc", nil).Record(Run{OrgID: "org-a"})
	(*Recorder)(nil).Record(Run{OrgID: "org-a"})
	NewRecorder(srv.URL, "", nil).Record(Run{OrgID: "org-a"})
}

func TestRunsAreRedactedBeforeTheyLeaveTheVoiceService(t *testing.T) {
	got := Redacted(Run{OrgID: "o", Question: "mail ravi@plant.example", Answer: "card 4111 1111 1111 1111", Trace: json.RawMessage(`[{"name":"x","detail":"9876543210"}]`)})
	all := got.Question + got.Answer + string(got.Trace)
	for _, leak := range []string{"ravi@plant.example", "4111", "9876543210"} {
		if strings.Contains(all, leak) {
			t.Fatalf("still holds %q: %s", leak, all)
		}
	}
	if !json.Valid(got.Trace) {
		t.Fatalf("redaction broke the trace JSON: %s", got.Trace)
	}
}
