package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// capabilityGate enforces authz.RouteRequirement on every request: the single route table decides what each route
// needs, and the auth service decides what the caller holds. The services behind the gateway do not check people
// (graph, actions and ingest trust the gateway), so this is where a worker is kept out of ingest, the graph explorer
// and the admin screens, whatever the browser shows.
//
// What a person holds is asked live from the auth service (their admin may have just changed it) and cached for a few
// seconds per person and graph. If the auth service cannot answer, the request is refused: never allowed by default.
type capabilityGate struct {
	authURL string
	client  *http.Client
	ttl     time.Duration

	mu    sync.Mutex
	cache map[string]cachedCaps
}

type cachedCaps struct {
	caps authz.CapSet
	at   time.Time
}

type capsCtxKey struct{}

// capsFrom returns the capabilities the gate looked up for this request, if any.
func capsFrom(ctx context.Context) (authz.CapSet, bool) {
	s, ok := ctx.Value(capsCtxKey{}).(authz.CapSet)
	return s, ok
}

func newCapabilityGate(authURL string) *capabilityGate {
	return &capabilityGate{
		authURL: strings.TrimRight(authURL, "/"),
		client:  &http.Client{Timeout: 5 * time.Second},
		ttl:     10 * time.Second,
		cache:   map[string]cachedCaps{},
	}
}

// requestGraph is the graph a request is about: the graph header, then the ?graph= parameter, else the default graph.
func requestGraph(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get(authz.HeaderGraph))
	if id == "" {
		id = strings.TrimSpace(r.URL.Query().Get("graph"))
	}
	if id == "" {
		return authz.DefaultGraphID
	}
	return id
}

func (g *capabilityGate) lookup(token, userID, graphID string) (authz.CapSet, error) {
	k := userID + "|" + graphID
	g.mu.Lock()
	if c, ok := g.cache[k]; ok && time.Since(c.at) < g.ttl {
		g.mu.Unlock()
		return c.caps, nil
	}
	g.mu.Unlock()

	req, err := http.NewRequest(http.MethodGet, g.authURL+"/v1/auth/capabilities?graph_id="+url.QueryEscape(graphID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	set := authz.CapSet{}
	switch resp.StatusCode {
	case http.StatusOK:
		var out struct {
			Capabilities []string `json:"capabilities"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			return nil, err
		}
		for _, c := range authz.ParseCapabilities(out.Capabilities) {
			set[c] = true
		}
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		// An unknown graph, or a token the auth service no longer accepts: nothing is granted.
	default:
		return nil, errAuthUnavailable
	}
	g.mu.Lock()
	if len(g.cache) > 10000 {
		g.cache = map[string]cachedCaps{} // bounded: a burst of distinct users cannot grow it without limit
	}
	g.cache[k] = cachedCaps{caps: set, at: time.Now()}
	g.mu.Unlock()
	return set, nil
}

type authUnavailable struct{}

func (authUnavailable) Error() string { return "the access check is unavailable" }

var errAuthUnavailable error = authUnavailable{}

func (g *capabilityGate) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r) // CORS preflight carries no credentials and changes nothing
			return
		}
		req, need := authz.RouteRequirement(r.Method, r.URL.Path)
		switch req {
		case authz.ReqPublic, authz.ReqOtherGate:
			next.ServeHTTP(w, r)
			return
		case authz.ReqUnknown:
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		c, ok := authz.ClaimsFromContext(r.Context())
		if !ok || c.OrgID == "" || c.UserID == "" {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		if req == authz.ReqSignedIn {
			next.ServeHTTP(w, r)
			return
		}
		graph := requestGraph(r)
		if !authz.ValidGraphID(graph) {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		caps, err := g.lookup(authz.BearerToken(r), c.UserID, graph)
		if err != nil {
			http.Error(w, "the access check is unavailable, try again", http.StatusServiceUnavailable)
			return
		}
		if !caps.Has(need) {
			http.Error(w, "you do not have permission to do this", http.StatusForbidden)
			return
		}
		if need == authz.CapOwnHistory && !caps.Has(authz.CapActivityView) {
			r.Header.Set(headerOwnOnly, "1") // the actions service then lists only the caller's own proposals
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), capsCtxKey{}, caps)))
	})
}
