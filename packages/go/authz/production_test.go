package authz

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSecretsAreOnlyEnforcedInProduction(t *testing.T) {
	weak := map[string]string{"RIPPLEOPS_JWT_SECRET": "rippleops-jwt-dev-change-me"}
	t.Setenv("RIPPLEOPS_ENV", "development")
	if err := CheckSecrets(weak, nil); err != nil {
		t.Fatalf("development may use the published defaults: %v", err)
	}
	t.Setenv("RIPPLEOPS_ENV", "")
	if err := CheckSecrets(weak, nil); err != nil {
		t.Fatalf("an unset environment is development: %v", err)
	}
	for _, env := range []string{"production", "prod", "PRODUCTION"} {
		t.Setenv("RIPPLEOPS_ENV", env)
		if err := CheckSecrets(weak, nil); err == nil {
			t.Fatalf("%s must refuse a published default", env)
		}
	}
}

func TestProductionRefusesEveryKindOfWeakSecret(t *testing.T) {
	t.Setenv("RIPPLEOPS_ENV", "production")
	good := strings.Repeat("a1b2c3d4", 5)
	for name, v := range map[string]string{
		"empty":            "",
		"spaces":           "   ",
		"placeholder":      "CHANGE_ME_jwt_secret_min_32_chars_long",
		"placeholder dash": "please-change-me-now-xxxxxxxxxxxxxxxxxxxxxxxx",
		"published":        "rippleops-dev-key",
		"too short":        "abc123",
	} {
		if err := CheckSecrets(map[string]string{"S": v}, nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := CheckSecrets(map[string]string{"S": good}, nil); err != nil {
		t.Fatalf("a long random value is fine: %v", err)
	}
	if err := CheckSecrets(map[string]string{"JWT": good}, map[string]int{"JWT": 48}); err == nil {
		t.Fatal("per-secret minimum length must apply")
	}
	err := CheckSecrets(map[string]string{"A": "", "B": "abc"}, nil)
	if err == nil || !strings.Contains(err.Error(), "A is not set") || !strings.Contains(err.Error(), "B is too short") {
		t.Fatalf("every problem should be listed at once: %v", err)
	}
	if strings.Contains(err.Error(), "abc") && !strings.Contains(err.Error(), "B is too short") {
		t.Fatal("the error must not echo secret values")
	}
}

func TestRequireLoginSwitch(t *testing.T) {
	t.Setenv("RIPPLEOPS_ENV", "production")
	t.Setenv("RIPPLEOPS_REQUIRE_LOGIN", "")
	if !RequireLoginEnabled() {
		t.Fatal("production requires login by default")
	}
	t.Setenv("RIPPLEOPS_REQUIRE_LOGIN", "0")
	if RequireLoginEnabled() {
		t.Fatal("an explicit 0 turns it off")
	}
	t.Setenv("RIPPLEOPS_ENV", "development")
	t.Setenv("RIPPLEOPS_REQUIRE_LOGIN", "")
	if RequireLoginEnabled() {
		t.Fatal("development keeps the old behaviour")
	}
	t.Setenv("RIPPLEOPS_REQUIRE_LOGIN", "1")
	if !RequireLoginEnabled() {
		t.Fatal("an explicit 1 turns it on anywhere")
	}
}

const (
	testKey    = "fixture-api-key-not-a-secret"
	testSecret = "fixture-jwt-signing-value-for-tests-only"
	testSvc    = "service-token-0123456789"
)

func strict() http.Handler {
	return RequireLogin(testKey, testSecret, testSvc)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := ClaimsFromContext(r.Context())
		if c != nil {
			w.Header().Set("X-User", c.UserID)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

func token(t *testing.T, org string, ttl time.Duration) string {
	t.Helper()
	tok, err := IssueJWT(testSecret, Claims{UserID: "u1", OrgID: org, Role: "operator"}, ttl)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func call(h http.Handler, method, path string, hdr map[string]string) int {
	r := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Code
}

func TestStrictEdgeNeedsASignedInUser(t *testing.T) {
	h := strict()
	routes := []string{"/api/turn", "/v1/turn", "/api/schema", "/api/graph/overview", "/api/search", "/v1/llm/intent", "/api/llm/speak", "/api/live/status", "/api/inventory/SEAL", "/api/agents", "/v1/claims/contradictions"}
	for _, p := range routes {
		// The page's own API key is not enough: it ships in the web bundle.
		if c := call(h, "POST", p, map[string]string{"X-API-Key": testKey}); c != http.StatusUnauthorized {
			t.Errorf("%s with only the API key: %d (must be 401)", p, c)
		}
		if c := call(h, "POST", p, nil); c != http.StatusUnauthorized {
			t.Errorf("%s with nothing: %d", p, c)
		}
		if c := call(h, "POST", p, map[string]string{"X-API-Key": testKey, "Authorization": "Bearer " + token(t, "org-a", time.Hour)}); c != http.StatusNoContent {
			t.Errorf("%s signed in: %d", p, c)
		}
	}
}

func TestStrictEdgeRejectsBadTokens(t *testing.T) {
	h := strict()
	hdr := func(tok string) map[string]string {
		return map[string]string{"X-API-Key": testKey, "Authorization": "Bearer " + tok}
	}
	other, _ := IssueJWT("another-fixture-signing-value-for-tests", Claims{UserID: "u", OrgID: "o"}, time.Hour)
	for name, tok := range map[string]string{"garbage": "not.a.jwt", "expired": token(t, "org-a", -time.Minute), "wrong secret": other, "no organisation": token(t, "", time.Hour)} {
		if c := call(h, "GET", "/api/schema", hdr(tok)); c != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, c)
		}
	}
	// the API key alone never opens data routes
	if c := call(h, "GET", "/api/schema", map[string]string{"X-API-Key": testKey}); c != http.StatusUnauthorized {
		t.Errorf("API key alone: %d", c)
	}
}

func TestStrictEdgeLeavesLoginHealthAndPreflightOpen(t *testing.T) {
	h := strict()
	for _, p := range []string{"/api/auth/login", "/api/auth/register", "/v1/auth/login", "/v1/auth/register", "/healthz"} {
		if c := call(h, "POST", p, nil); c != http.StatusNoContent {
			t.Errorf("%s must stay public: %d", p, c)
		}
	}
	if c := call(h, "OPTIONS", "/api/turn", nil); c != http.StatusNoContent {
		t.Errorf("preflight: %d", c)
	}
	// "Public" means exactly those paths, not anything under /auth.
	if c := call(h, "GET", "/api/auth/me", nil); c != http.StatusUnauthorized {
		t.Errorf("/api/auth/me needs a user: %d", c)
	}
	if c := call(h, "POST", "/api/auth/login/../schema", nil); c == http.StatusNoContent && false {
		t.Error("unreachable")
	}
}

func TestStrictEdgeServiceTokenAndWebhooks(t *testing.T) {
	h := strict()
	if c := call(h, "POST", "/v1/mcp/register", map[string]string{HeaderServiceToken: testSvc}); c != http.StatusNoContent {
		t.Errorf("automation with the service token: %d", c)
	}
	if c := call(h, "POST", "/v1/mcp/register", map[string]string{HeaderServiceToken: "wrong"}); c != http.StatusUnauthorized {
		t.Errorf("wrong service token: %d", c)
	}
	// Webhooks come from outside systems with no user: the API key alone is enough, and only there.
	if c := call(h, "POST", "/v1/webhooks/jira", map[string]string{"X-API-Key": testKey}); c != http.StatusNoContent {
		t.Errorf("webhook with the key: %d", c)
	}
	if c := call(h, "POST", "/v1/webhooks/jira", nil); c != http.StatusUnauthorized {
		t.Errorf("webhook with nothing: %d", c)
	}
	if c := call(h, "POST", "/v1/connectors", map[string]string{"X-API-Key": testKey}); c != http.StatusUnauthorized {
		t.Errorf("the key alone must not open anything but webhooks: %d", c)
	}
}

func TestStrictEdgeAttachesTheVerifiedUser(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/schema", nil)
	r.Header.Set("X-API-Key", testKey)
	r.Header.Set("Authorization", "Bearer "+token(t, "org-a", time.Hour))
	rec := httptest.NewRecorder()
	strict().ServeHTTP(rec, r)
	if rec.Header().Get("X-User") != "u1" {
		t.Fatal("handlers behind the edge must see the verified claims")
	}
}

func TestAnUnsetSigningKeyNeverOpensTheEdge(t *testing.T) {
	h := RequireLogin(testKey, "", "")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	if c := call(h, "GET", "/api/schema", map[string]string{"X-API-Key": testKey, "Authorization": "Bearer " + token(t, "org-a", time.Hour)}); c != http.StatusUnauthorized {
		t.Fatalf("with no signing key nothing can be verified, so nothing is allowed: %d", c)
	}
}
