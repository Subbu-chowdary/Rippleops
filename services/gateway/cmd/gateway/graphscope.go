package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// graphResolver lets a request name one of its organisation's graphs. The auth service decides whether the signed-in
// user may open it and what its store key is; the gateway then puts that key on the request. Services behind the
// gateway already store each organisation's data under the store key, so they need no graph logic of their own.
type graphResolver struct {
	authURL string
	client  *http.Client
	ttl     time.Duration

	mu    sync.Mutex
	cache map[string]cachedAccess
}

type cachedAccess struct {
	key      string
	canWrite bool
	denied   bool
	at       time.Time
}

func newGraphResolver(authURL string) *graphResolver {
	return &graphResolver{authURL: strings.TrimRight(authURL, "/"), client: &http.Client{Timeout: 5 * time.Second}, ttl: 15 * time.Second, cache: map[string]cachedAccess{}}
}

// lookup asks the auth service, forwarding the caller's own token so the answer is about that user.
func (g *graphResolver) lookup(token, userID, graphID string) (cachedAccess, error) {
	k := userID + "|" + graphID
	g.mu.Lock()
	if c, ok := g.cache[k]; ok && time.Since(c.at) < g.ttl {
		g.mu.Unlock()
		return c, nil
	}
	g.mu.Unlock()

	req, err := http.NewRequest(http.MethodGet, g.authURL+"/v1/graphs/"+graphID+"/access", nil)
	if err != nil {
		return cachedAccess{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := g.client.Do(req)
	if err != nil {
		return cachedAccess{}, err
	}
	defer resp.Body.Close()
	c := cachedAccess{at: time.Now()}
	switch resp.StatusCode {
	case http.StatusOK:
		var out struct {
			StoreKey string `json:"store_key"`
			CanWrite bool   `json:"can_write"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.StoreKey == "" {
			return cachedAccess{}, errBadAccessResponse
		}
		c.key, c.canWrite = out.StoreKey, out.CanWrite
	case http.StatusNotFound, http.StatusForbidden, http.StatusUnauthorized:
		c.denied = true
	default:
		return cachedAccess{}, errBadAccessResponse // do not cache an error: a blip must not lock people out
	}
	g.mu.Lock()
	g.cache[k] = c
	g.mu.Unlock()
	return c, nil
}

type gwErr string

func (e gwErr) Error() string { return string(e) }

const errBadAccessResponse = gwErr("auth service returned an unexpected answer")

func isRead(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// readPosts are POST routes that only read: searching, asking a question and the language helpers. A member who may
// only read a graph can use them. Asking can still lead to a change (a work order is proposed and confirmed through
// it), so every request from a read-only member is also marked read-only for the voice service, which then refuses any
// tool that changes data.
var readPosts = map[string]bool{
	"/api/search": true, "/api/search/prefetch": true, "/v1/search": true, "/v1/search/prefetch": true,
	"/api/turn": true, "/v1/turn": true,
	"/api/llm/intent": true, "/api/llm/speak": true, "/api/llm/slots": true,
}

// onlyReads reports whether the request cannot change data by itself.
func onlyReads(r *http.Request) bool {
	if isRead(r.Method) {
		return true
	}
	return r.Method == http.MethodPost && readPosts[strings.TrimSuffix(r.URL.Path, "/")]
}

// Middleware must run after the JWT has been parsed into the request context.
func (g *graphResolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Whatever a client sends, the internal headers are the gateway's alone.
		r.Header.Del(authz.HeaderGraphKey)
		r.Header.Del(authz.HeaderReadOnly)
		id := strings.TrimSpace(r.Header.Get(authz.HeaderGraph))
		if id == "" {
			id = strings.TrimSpace(r.URL.Query().Get("graph"))
		}
		// Managing graphs and agents, and signing in or out, are about the organisation or the user, not about one graph's data.
		managing := false
		for _, p := range []string{"/api/graphs", "/v1/graphs", "/api/auth", "/v1/auth", "/api/agents", "/v1/agents", "/api/agent-runs", "/v1/agent-runs", "/api/me", "/v1/me", "/api/api-clients", "/v1/api-clients", "/api/audit-events", "/v1/audit-events"} {
			if strings.HasPrefix(r.URL.Path, p) {
				managing = true
			}
		}
		if managing {
			next.ServeHTTP(w, r)
			return
		}
		if id == "" || id == authz.DefaultGraphID {
			// The default graph is open to the whole organisation. What a person may do in it is decided by the
			// capability gate in front of this middleware (route by route, from live capabilities); here only the
			// read-only mark for the voice service is set: without work_orders, voice must not propose or confirm.
			// (Requests with no signed-in user, such as service traffic, are not decided here.)
			if c, ok := authz.ClaimsFromContext(r.Context()); ok && c.OrgID != "" {
				if caps, ok := capsFrom(r.Context()); !ok || !caps.Has(authz.CapWorkOrders) {
					r.Header.Set(authz.HeaderReadOnly, "1")
				}
			}
			next.ServeHTTP(w, r)
			return
		}
		if !authz.ValidGraphID(id) {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		c, ok := authz.ClaimsFromContext(r.Context())
		if !ok || c.OrgID == "" {
			http.Error(w, "sign in to use a graph", http.StatusUnauthorized)
			return
		}
		a, err := g.lookup(authz.BearerToken(r), c.UserID, id)
		if err != nil {
			http.Error(w, "graph access check failed", http.StatusBadGateway)
			return
		}
		if a.denied {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		// In a named graph, membership caps what the capabilities allow: a viewer member cannot write there whatever
		// their role grants elsewhere.
		if !a.canWrite {
			if !onlyReads(r) {
				http.Error(w, "this graph is read-only for you", http.StatusForbidden)
				return
			}
			r.Header.Set(authz.HeaderReadOnly, "1")
		} else if caps, ok := capsFrom(r.Context()); !ok || !caps.Has(authz.CapWorkOrders) {
			r.Header.Set(authz.HeaderReadOnly, "1")
		}
		r.Header.Set(authz.HeaderGraphKey, a.key)
		next.ServeHTTP(w, r)
	})
}

// applyGraphKey swaps the organisation's store key for the granted graph's key. It only ever acts on a JWT-resolved
// tenant, so service-token and default-organisation traffic cannot be redirected to another graph.
func applyGraphKey(r *http.Request, viaJWT bool) {
	key := r.Header.Get(authz.HeaderGraphKey)
	r.Header.Del(authz.HeaderGraphKey)
	r.Header.Del(authz.HeaderGraph)
	if key != "" && viaJWT {
		r.Header.Set(authz.HeaderStoreKey, key)
	}
}
