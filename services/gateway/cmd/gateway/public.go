package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/ratelimit"
)

// The public API lets other systems use RippleOps with a per-client key instead of a person's sign-in:
//
//	GET  /v1/public/whoami   what this key is allowed to do
//	POST /v1/public/search   {"query": "...", "limit": 5}
//	POST /v1/public/chat     {"text": "...", "language": "en-IN"}   (the key's agent, if it has one)
//	POST /v1/public/mcp      Model Context Protocol (JSON-RPC over HTTP): search_knowledge, check_inventory, ask
//
// It can only read. Nothing here proposes or confirms an action, so there is no path from an API key to a change
// in another system. Each key is tied to one organisation, one graph and optionally one published agent, and its
// requests are rebuilt here from a few validated fields; nothing the client sends is forwarded as-is.
const publicPrefix = "/v1/public/"

type apiPrincipal struct {
	ClientID string   `json:"client_id"`
	OrgID    string   `json:"org_id"`
	GraphID  string   `json:"graph_id"`
	StoreKey string   `json:"store_key"`
	Scopes   []string `json:"scopes"`
	AgentOK  bool     `json:"agent_ok"`
	Agent    *struct {
		ID    string   `json:"id"`
		Name  string   `json:"name"`
		Tools []string `json:"tools"`
	} `json:"agent"`
}

func (p *apiPrincipal) has(scope string) bool {
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// keyResolver turns a key into a principal by asking the auth service. Answers are cached for a few seconds so a
// busy client does not hit the database on every call, which also bounds how long a revoked key keeps working.
type keyResolver struct {
	authURL, serviceToken string
	client                *http.Client
	ttl, negTTL           time.Duration

	mu    sync.Mutex
	cache map[string]cachedKey
}

type cachedKey struct {
	p  *apiPrincipal // nil: the key is not valid
	at time.Time
}

var errKeyService = errors.New("key service unavailable")

func newKeyResolver(authURL, serviceToken string) *keyResolver {
	return &keyResolver{authURL: strings.TrimRight(authURL, "/"), serviceToken: serviceToken, client: &http.Client{Timeout: 4 * time.Second}, ttl: 10 * time.Second, negTTL: 5 * time.Second, cache: map[string]cachedKey{}}
}

func (k *keyResolver) resolve(key string) (*apiPrincipal, error) {
	ck := cacheKey(key)
	k.mu.Lock()
	if c, ok := k.cache[ck]; ok {
		ttl := k.ttl
		if c.p == nil {
			ttl = k.negTTL
		}
		if time.Since(c.at) < ttl {
			k.mu.Unlock()
			return c.p, nil
		}
	}
	k.mu.Unlock()

	body, _ := json.Marshal(map[string]string{"key": key})
	req, err := http.NewRequest(http.MethodPost, k.authURL+"/v1/internal/api-keys/verify", bytes.NewReader(body))
	if err != nil {
		return nil, errKeyService
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(authz.HeaderServiceToken, k.serviceToken)
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, errKeyService
	}
	defer resp.Body.Close()
	var p *apiPrincipal
	switch resp.StatusCode {
	case http.StatusOK:
		p = &apiPrincipal{}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(p); err != nil || p.OrgID == "" || p.StoreKey == "" {
			return nil, errKeyService
		}
	case http.StatusNotFound:
		p = nil
	default:
		return nil, errKeyService // not cached: a blip must neither lock clients out nor let a revoked key linger
	}
	k.mu.Lock()
	if len(k.cache) > 2000 {
		k.cache = map[string]cachedKey{}
	}
	k.cache[ck] = cachedKey{p: p, at: time.Now()}
	k.mu.Unlock()
	return p, nil
}

type publicAPI struct {
	keys                    *keyResolver
	graphURL, voiceURL      string
	jwtSecret, serviceToken string
	limiter                 *ratelimit.Limiter
	trusted                 int
	client                  *http.Client
}

func newPublicAPI(authURL, graphURL, voiceURL, jwtSecret, serviceToken string, trustedProxies int) *publicAPI {
	cfg := limitFromEnv("APIKEY", 60, 30)
	var l *ratelimit.Limiter
	if cfg.perMinute > 0 {
		l = ratelimit.New(cfg.perMinute, cfg.burst)
	}
	return &publicAPI{keys: newKeyResolver(authURL, serviceToken), graphURL: strings.TrimRight(graphURL, "/"), voiceURL: strings.TrimRight(voiceURL, "/"), jwtSecret: jwtSecret, serviceToken: serviceToken, limiter: l, trusted: trustedProxies, client: &http.Client{Timeout: 30 * time.Second}}
}

func keyFromRequest(r *http.Request) string {
	if t := authz.BearerToken(r); strings.HasPrefix(t, "rop_") {
		return t
	}
	if k := strings.TrimSpace(r.Header.Get("X-API-Key")); strings.HasPrefix(k, "rop_") {
		return k
	}
	return ""
}

func plain(w http.ResponseWriter, code int, msg string) { http.Error(w, msg, code) }

// Middleware answers /v1/public/ itself and passes everything else on.
func (a *publicAPI) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, publicPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		key := keyFromRequest(r)
		if key == "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="rippleops-api"`)
			plain(w, http.StatusUnauthorized, "send your API key as 'Authorization: Bearer rop_...'")
			return
		}
		p, err := a.keys.resolve(key)
		if errors.Is(err, errKeyService) {
			plain(w, http.StatusServiceUnavailable, "try again shortly")
			return
		}
		if p == nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="rippleops-api"`)
			plain(w, http.StatusUnauthorized, "invalid or revoked API key")
			return
		}
		if a.limiter != nil {
			if ok, wait := a.limiter.Allow(p.ClientID, time.Now()); !ok {
				secs := int(wait.Seconds()) + 1
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				plain(w, http.StatusTooManyRequests, fmt.Sprintf("too many requests, try again in %d seconds", secs))
				return
			}
		}
		if p.Agent == nil && !p.AgentOK {
			plain(w, http.StatusConflict, "the agent for this key is not available; ask an admin to check the key")
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == publicPrefix+"whoami":
			a.whoami(w, p)
		case r.Method == http.MethodPost && r.URL.Path == publicPrefix+"search":
			a.search(w, r, p)
		case r.Method == http.MethodPost && r.URL.Path == publicPrefix+"chat":
			a.chat(w, r, p)
		case r.Method == http.MethodPost && r.URL.Path == publicPrefix+"mcp":
			a.mcp(w, r, p)
		case r.URL.Path == publicPrefix+"mcp":
			w.Header().Set("Allow", "POST")
			plain(w, http.StatusMethodNotAllowed, "this MCP endpoint only accepts POST")
		default:
			plain(w, http.StatusNotFound, "unknown endpoint")
		}
	})
}

func (a *publicAPI) whoami(w http.ResponseWriter, p *apiPrincipal) {
	out := map[string]any{"client_id": p.ClientID, "graph_id": p.GraphID, "scopes": p.Scopes, "read_only": true}
	if p.Agent != nil {
		out["agent"] = map[string]any{"id": p.Agent.ID, "name": p.Agent.Name}
	}
	writeJSON(w, out)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		plain(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func needs(w http.ResponseWriter, p *apiPrincipal, scope string) bool {
	if p.has(scope) {
		return true
	}
	plain(w, http.StatusForbidden, "this key does not have the '"+scope+"' scope")
	return false
}

// tenantHeaders is the only place a public request gets its organisation, store and identity: from the key.
func (a *publicAPI) tenantHeaders(h http.Header, p *apiPrincipal) {
	h.Set(authz.HeaderOrgID, p.OrgID)
	h.Set(authz.HeaderStoreKey, p.StoreKey)
	h.Set(authz.HeaderUserID, "key:"+p.ClientID)
	h.Set(authz.HeaderReadOnly, "1")
	h.Set(authz.HeaderServiceToken, a.serviceToken)
}

func (a *publicAPI) call(method, target string, body []byte, p *apiPrincipal, token string) (int, []byte, error) {
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	a.tenantHeaders(req.Header, p)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, out, err
}

type searchBody struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

func (a *publicAPI) runSearch(p *apiPrincipal, query string, limit int) (int, []byte, error) {
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	body, _ := json.Marshal(map[string]any{"query": query, "top_k": limit})
	return a.call(http.MethodPost, a.graphURL+"/v1/search", body, p, "")
}

func (a *publicAPI) search(w http.ResponseWriter, r *http.Request, p *apiPrincipal) {
	if !needs(w, p, "search") {
		return
	}
	var b searchBody
	if !decodeBody(w, r, &b) {
		return
	}
	b.Query = strings.TrimSpace(b.Query)
	if b.Query == "" || len([]rune(b.Query)) > 500 {
		plain(w, http.StatusBadRequest, "query is required and must be at most 500 characters")
		return
	}
	code, out, err := a.runSearch(p, b.Query, b.Limit)
	a.relay(w, code, out, err)
}

func (a *publicAPI) relay(w http.ResponseWriter, code int, out []byte, err error) {
	if err != nil {
		slog.Warn("public api upstream failed", "error", err)
		plain(w, http.StatusBadGateway, "upstream unavailable")
		return
	}
	if code >= 500 {
		plain(w, http.StatusBadGateway, "upstream error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(out)
}

type chatBody struct {
	Text     string `json:"text"`
	Language string `json:"language"`
}

var langRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})?$`)

// turn runs one read-only conversation turn as the key's agent (or the default assistant).
func (a *publicAPI) turn(p *apiPrincipal, text, language string) (int, []byte, error) {
	if !langRe.MatchString(language) {
		language = "en-IN"
	}
	req := map[string]any{"text": text, "language": language}
	token := ""
	if p.Agent != nil {
		req["agent_id"] = p.Agent.ID
		// The agent's policy is fetched with a token, like for a person. Mint a short-lived one for this key's
		// identity: an operator in the key's organisation, never an admin.
		t, err := authz.IssueJWT(a.jwtSecret, authz.Claims{UserID: "key:" + p.ClientID, OrgID: p.OrgID, StoreKey: p.StoreKey, Role: "operator"}, 2*time.Minute)
		if err != nil {
			return 0, nil, err
		}
		token = t
	}
	body, _ := json.Marshal(req)
	return a.call(http.MethodPost, a.voiceURL+"/v1/turn", body, p, token)
}

func (a *publicAPI) chat(w http.ResponseWriter, r *http.Request, p *apiPrincipal) {
	if !needs(w, p, "chat") {
		return
	}
	var b chatBody
	if !decodeBody(w, r, &b) {
		return
	}
	b.Text = strings.TrimSpace(b.Text)
	if b.Text == "" || len([]rune(b.Text)) > 2000 {
		plain(w, http.StatusBadRequest, "text is required and must be at most 2000 characters")
		return
	}
	code, out, err := a.turn(p, b.Text, b.Language)
	a.relay(w, code, out, err)
}

// cacheKey is what the cache is indexed by, so the key itself is not kept in memory longer than a request.
func cacheKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}
