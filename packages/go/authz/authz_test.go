package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequireServiceTokenOrJWT(t *testing.T) {
	const svc = "svc-secret"
	secret := "jwt-secret"
	tok, err := IssueJWT(secret, Claims{UserID: "u1", OrgID: "org-1", StoreKey: "store-1", Role: "operator"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	hit := false
	h := RequireServiceTokenOrJWT(svc, secret, func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/actions/propose", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent || !hit {
		t.Fatalf("jwt path %d hit=%v", rr.Code, hit)
	}
	if req.Header.Get(HeaderOrgID) != "org-1" {
		t.Fatalf("org header %q", req.Header.Get(HeaderOrgID))
	}
	if req.Header.Get(HeaderStoreKey) != "store-1" {
		t.Fatalf("store key %q", req.Header.Get(HeaderStoreKey))
	}

	hit = false
	req = httptest.NewRequest(http.MethodPost, "/v1/actions/propose", nil)
	req.Header.Set(HeaderServiceToken, svc)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent || !hit {
		t.Fatalf("svc path %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/actions/propose", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", rr.Code)
	}
}

func TestRequireAPIKeyOrJWT(t *testing.T) {
	h := RequireAPIKeyOrJWT("api-key", "jwt-secret")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusNoContent {
		t.Fatalf("healthz %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/auth/register", nil))
	if rr.Code != http.StatusNoContent {
		t.Fatalf("public register %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/search", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("no auth want 401 got %d", rr.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/search", nil)
	req.Header.Set(HeaderAPIKey, "api-key")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("api key %d", rr.Code)
	}

	tok, err := IssueJWT("jwt-secret", Claims{UserID: "u", OrgID: "o", Role: "operator"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/v1/search", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("jwt %d", rr.Code)
	}

	open := RequireAPIKeyOrJWT("", "")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rr = httptest.NewRecorder()
	open.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/search", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("empty config want 503 got %d", rr.Code)
	}
}

func TestRequireServiceToken(t *testing.T) {
	h := RequireServiceToken("svc", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/seed", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 got %d", rr.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/seed", nil)
	req.Header.Set(HeaderServiceToken, "svc")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("want 204 got %d", rr.Code)
	}
}
