package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

func main() {
	addr := env("AUTH_HTTP_ADDR", ":8085")
	dsn := firstNonEmpty(os.Getenv("DATABASE_URL"), os.Getenv("RIPPLEOPS_METADATA_DSN"))
	jwtSecret := env("RIPPLEOPS_JWT_SECRET", "rippleops-jwt-dev-change-me")
	bootstrapInvite := env("RIPPLEOPS_BOOTSTRAP_INVITE", "RIPPLE-DEMO")
	bootstrapOrg := env("RIPPLEOPS_BOOTSTRAP_ORG", "RippleOps Demo")
	referralCode := env("RIPPLEOPS_REFERRAL_CODE", store.DefaultReferralCode) // LETMEIN from env

	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, dsn)
	if err != nil {
		log.Error("auth store open failed", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.BootstrapInvite(ctx, bootstrapInvite, bootstrapOrg); err != nil {
		log.Error("bootstrap invite failed", "error", err)
		os.Exit(1)
	}
	st.SetAlwaysAllowedInvite(referralCode)
	if err := st.EnsureAlwaysAllowedReferral(ctx, bootstrapOrg); err != nil {
		log.Error("always-allowed referral failed", "error", err, "code", referralCode)
		os.Exit(1)
	}
	log.Info("auth bootstrap invite ready", "code", bootstrapInvite, "referral", referralCode)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"status": "ok", "service": "auth"})
	})

	mux.HandleFunc("POST /v1/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Email      string `json:"email"`
			Password   string `json:"password"`
			Name       string `json:"name"`
			InviteCode string `json:"invite_code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, err := st.Register(r.Context(), store.RegisterInput{
			Email: body.Email, Password: body.Password, Name: body.Name, InviteCode: body.InviteCode,
		})
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		sk := res.Org.StoreKey
		if sk == "" {
			sk = res.Org.ID
		}
		token, err := authz.IssueJWT(jwtSecret, authz.Claims{
			UserID: res.User.ID, OrgID: res.User.OrgID, StoreKey: sk,
			Email: res.User.Email, Role: res.User.Role,
		}, 24*time.Hour)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{
			"token":                token,
			"user":                 res.User,
			"org":                  res.Org,
			"invite_code_to_share": res.InviteCodeToShare,
			"message":              shareMessage(res.InviteCodeToShare),
		})
	})

	mux.HandleFunc("POST /v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		u, org, err := st.Authenticate(r.Context(), body.Email, body.Password)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		sk := org.StoreKey
		if sk == "" {
			sk = org.ID
		}
		token, err := authz.IssueJWT(jwtSecret, authz.Claims{
			UserID: u.ID, OrgID: u.OrgID, StoreKey: sk,
			Email: u.Email, Role: u.Role,
		}, 24*time.Hour)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"token": token, "user": u, "org": org})
	})

	mux.HandleFunc("GET /v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		u, err := st.GetUserByID(r.Context(), c.UserID)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		used, limit, storeKey, _ := st.SeatUsage(r.Context(), c.OrgID)
		writeJSON(w, map[string]any{
			"user": u, "claims": c,
			"seats": map[string]any{"used": used, "limit": limit, "store_key": storeKey},
		})
	})

	mux.HandleFunc("GET /v1/admin/users", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireAdmin(r, jwtSecret)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		users, err := st.ListUsers(r.Context(), c.OrgID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		used, limit, storeKey, _ := st.SeatUsage(r.Context(), c.OrgID)
		writeJSON(w, map[string]any{
			"users": users,
			"seats": map[string]any{"used": used, "limit": limit, "store_key": storeKey},
		})
	})

	mux.HandleFunc("GET /v1/admin/invites", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireAdmin(r, jwtSecret)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		invites, err := st.ListInvites(r.Context(), c.OrgID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"invites": invites})
	})

	mux.HandleFunc("POST /v1/admin/invites", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireAdmin(r, jwtSecret)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		var body struct {
			Role    string `json:"role"`
			MaxUses int    `json:"max_uses"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		inv, err := st.CreateInvite(r.Context(), c.OrgID, body.Role, c.UserID, body.MaxUses)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{
			"invite":  inv,
			"message": "Give this code to teammates so they can register: " + inv.Code,
		})
	})

	mux.HandleFunc("GET /v1/admin/ingest-jobs", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireAdmin(r, jwtSecret)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		jobs, err := st.ListIngestJobs(r.Context(), c.OrgID, 50)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"jobs": jobs})
	})

	mux.HandleFunc("POST /v1/admin/ingest-jobs", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireAdmin(r, jwtSecret)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		var body struct {
			WorkflowID string `json:"workflow_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		job, err := st.CreateIngestJob(r.Context(), c.OrgID, c.UserID, body.WorkflowID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"job": job})
	})

	mux.HandleFunc("PATCH /v1/admin/ingest-jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		// Internal worker callback (service token or admin JWT).
		svc := env("RIPPLEOPS_SERVICE_TOKEN", "")
		tok := r.Header.Get(authz.HeaderServiceToken)
		if !(svc != "" && authz.Equal(tok, svc)) {
			if _, err := requireAdmin(r, jwtSecret); err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		id := r.PathValue("id")
		var body struct {
			Status string          `json:"status"`
			Stage  string          `json:"stage"`
			Detail json.RawMessage `json:"detail"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := st.UpdateIngestJob(r.Context(), id, body.Status, body.Stage, body.Detail); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"status": "ok"})
	})

	httpServer := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		log.Info("auth-service listening", "addr", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("auth http error", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(c)
}

func claimsFrom(r *http.Request, secret string) (*authz.Claims, error) {
	tok := authz.BearerToken(r)
	if tok == "" {
		return nil, errors.New("unauthorized")
	}
	return authz.ParseJWT(secret, tok)
}

func requireAdmin(r *http.Request, secret string) (*authz.Claims, error) {
	c, err := claimsFrom(r, secret)
	if err != nil {
		return nil, err
	}
	if !authz.HasRole(c, "admin") {
		return nil, store.ErrForbidden
	}
	return c, nil
}

func writeStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrConflict):
		http.Error(w, "email already registered", http.StatusConflict)
	case errors.Is(err, store.ErrSeatLimit):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, store.ErrInvalidInvite):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, store.ErrForbidden), errors.Is(err, store.ErrNotFound):
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func statusFor(err error) int {
	if errors.Is(err, store.ErrForbidden) {
		return http.StatusForbidden
	}
	return http.StatusUnauthorized
}

func shareMessage(code string) string {
	if code == "" {
		return "Registration successful. Ask an admin for more invite codes."
	}
	return "Registration successful. Give this invite code to teammates: " + code
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
