package authz

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequireJWTOrServiceToken(t *testing.T) {
	tok, err := IssueJWT("sec", Claims{UserID: "u", OrgID: "org-x", StoreKey: "sk-x", Role: "operator"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	hit := false
	h := RequireJWTOrServiceToken("sec", "svc", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusNoContent)
	}))

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/work-orders", nil))
	if rr.Code != http.StatusUnauthorized || hit {
		t.Fatalf("want 401 got %d", rr.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/work-orders", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent || !hit {
		t.Fatalf("jwt %d", rr.Code)
	}
	if req.Header.Get(HeaderOrgID) != "org-x" {
		t.Fatalf("org %q", req.Header.Get(HeaderOrgID))
	}

	hit = false
	req = httptest.NewRequest(http.MethodPost, "/v1/work-orders", nil)
	req.Header.Set(HeaderServiceToken, "svc")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent || !hit {
		t.Fatalf("svc %d", rr.Code)
	}
}

func TestStripClientTenantHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderOrgID, "spoof")
	req.Header.Set(HeaderStoreKey, "spoof")
	req.Header.Set(HeaderUserID, "spoof")
	StripClientTenantHeaders(req)
	if req.Header.Get(HeaderOrgID) != "" || req.Header.Get(HeaderStoreKey) != "" || req.Header.Get(HeaderUserID) != "" {
		t.Fatal("expected strip")
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderOrgID, "keep")
	req.Header.Set(HeaderServiceToken, "svc")
	StripClientTenantHeaders(req)
	if req.Header.Get(HeaderOrgID) != "keep" {
		t.Fatal("service token should keep org")
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderOrgID, "from-jwt")
	ctx := WithClaims(req.Context(), &Claims{OrgID: "real"})
	req = req.WithContext(ctx)
	StripClientTenantHeaders(req)
	if req.Header.Get(HeaderOrgID) != "from-jwt" {
		t.Fatal("JWT context should skip strip (inject overwrites later)")
	}
}
