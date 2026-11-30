// Package agentclient is how the voice service talks to the auth service about agents: it asks what an agent may do
// (with the caller's own token, so "may this person use it" is decided centrally) and reports what each run did.
package agentclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/redact"
)

var (
	// ErrNotAvailable means the agent does not exist or the caller may not use it. They are the same answer on purpose.
	ErrNotAvailable = errors.New("agent not available")
	// ErrWrongGraph means the agent works on a different graph from the one the request is scoped to.
	ErrWrongGraph = errors.New("agent belongs to another graph")
)

type Resolver struct {
	AuthURL string
	Client  *http.Client
	TTL     time.Duration // how long an answer is reused; keeps a conversation from asking on every turn

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	p  *agentpolicy.Policy
	at time.Time
}

func NewResolver(authURL string) *Resolver {
	return &Resolver{AuthURL: strings.TrimRight(authURL, "/"), Client: &http.Client{Timeout: 4 * time.Second}, TTL: 15 * time.Second, cache: map[string]cached{}}
}

func cacheKey(token, agentID string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:8]) + "|" + agentID // never keep the token itself
}

// Policy returns the agent's policy for the caller whose token this is. storeKey is the store the request is scoped
// to; an agent for another graph is refused, so an agent cannot be pointed at data it was not built for.
func (r *Resolver) Policy(ctx context.Context, token, agentID, storeKey string) (*agentpolicy.Policy, error) {
	if r == nil || r.AuthURL == "" {
		return nil, fmt.Errorf("agents are not configured on this server")
	}
	if token == "" || agentID == "" {
		return nil, ErrNotAvailable
	}
	k := cacheKey(token, agentID)
	r.mu.Lock()
	if c, ok := r.cache[k]; ok && time.Since(c.at) < r.TTL {
		r.mu.Unlock()
		return checkStore(c.p, storeKey)
	}
	r.mu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.AuthURL+"/v1/agents/"+url.PathEscape(agentID)+"/policy", nil)
	if err != nil {
		return nil, ErrNotAvailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the agent service: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return nil, ErrNotAvailable
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("agent service returned %d", resp.StatusCode) // not cached: an outage must not stick
	}
	var p agentpolicy.Policy
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil || p.AgentID == "" {
		return nil, fmt.Errorf("agent service returned an unreadable policy")
	}
	r.mu.Lock()
	r.cache[k] = cached{p: &p, at: time.Now()}
	r.mu.Unlock()
	return checkStore(&p, storeKey)
}

func checkStore(p *agentpolicy.Policy, storeKey string) (*agentpolicy.Policy, error) {
	if p.StoreKey != "" && storeKey != "" && p.StoreKey != storeKey {
		return nil, ErrWrongGraph
	}
	cp := *p
	return &cp, nil
}

// Run is one turn, as reported to the auth service.
type Run struct {
	OrgID     string          `json:"org_id"`
	GraphID   string          `json:"graph_id,omitempty"`
	AgentID   string          `json:"agent_id,omitempty"`
	UserID    string          `json:"user_id,omitempty"`
	Channel   string          `json:"channel"`
	Question  string          `json:"question"`
	Answer    string          `json:"answer"`
	Intent    string          `json:"intent"`
	ToolsUsed []string        `json:"tools_used"`
	LatencyMS int64           `json:"latency_ms"`
	Outcome   string          `json:"outcome"`
	Trace     json.RawMessage `json:"trace,omitempty"`
}

type Recorder struct {
	AuthURL      string
	ServiceToken string
	Client       *http.Client
	Log          *slog.Logger
}

func NewRecorder(authURL, serviceToken string, log *slog.Logger) *Recorder {
	if log == nil {
		log = slog.Default()
	}
	return &Recorder{AuthURL: strings.TrimRight(authURL, "/"), ServiceToken: serviceToken, Client: &http.Client{Timeout: 3 * time.Second}, Log: log}
}

// Redacted returns the run with sensitive values (emails, card and ID numbers, phone numbers, keys) replaced, so
// run history never stores them. The people asking and answering are not changed, only what they said.
func Redacted(run Run) Run {
	run.Question, _ = redact.Text(run.Question)
	run.Answer, _ = redact.Text(run.Answer)
	if len(run.Trace) > 0 {
		t, _ := redact.Text(string(run.Trace))
		run.Trace = json.RawMessage(t)
	}
	return run
}

// Record reports a run in the background. It never blocks or fails the conversation: a lost record is logged and dropped.
func (rc *Recorder) Record(run Run) {
	if rc == nil || rc.AuthURL == "" || rc.ServiceToken == "" || run.OrgID == "" {
		return
	}
	run = Redacted(run)
	go func() {
		raw, err := json.Marshal(run)
		if err != nil {
			return
		}
		req, err := http.NewRequest(http.MethodPost, rc.AuthURL+"/v1/internal/agent-runs", bytes.NewReader(raw))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(authz.HeaderServiceToken, rc.ServiceToken)
		resp, err := rc.Client.Do(req)
		if err != nil {
			rc.Log.Warn("agent run not recorded", "error", err)
			return
		}
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			rc.Log.Warn("agent run not recorded", "status", resp.StatusCode)
		}
	}()
}

// GraphIDFromStoreKey recovers the graph a store key belongs to: "org--g0123456789ab" is that graph, anything else is the default.
func GraphIDFromStoreKey(storeKey string) string {
	if i := strings.LastIndex(storeKey, "--"); i >= 0 {
		if id := storeKey[i+2:]; authz.ValidGraphID(id) && id != authz.DefaultGraphID {
			return id
		}
	}
	return authz.DefaultGraphID
}

// Outcome names what a turn amounted to, for the run history.
func Outcome(refused, blocked, needsConfirm bool, intent string, failed bool) string {
	switch {
	case failed:
		return "error"
	case refused:
		return "refused"
	case blocked:
		return "blocked"
	case needsConfirm:
		return "needs_confirm"
	case intent == "confirm_action":
		return "confirmed"
	}
	return "answered"
}
