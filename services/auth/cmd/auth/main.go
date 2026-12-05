package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/connector/oauth"
	"github.com/rippleops/rippleops/packages/go/logging"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

type oauthPending struct {
	OrgID       string
	Provider    string
	ConnectorID string
	RedirectURI string
	Verifier    string
	Expires     time.Time
}

func main() {
	addr := env("AUTH_HTTP_ADDR", ":8085")
	dsn := firstNonEmpty(os.Getenv("DATABASE_URL"), os.Getenv("RIPPLEOPS_METADATA_DSN"))
	jwtSecret := env("RIPPLEOPS_JWT_SECRET", "rippleops-jwt-dev-change-me")
	tokenTTL := durationEnv("RIPPLEOPS_JWT_TTL", 8*time.Hour)
	attempts := newLockout(intEnv("RIPPLEOPS_LOGIN_MAX_FAILS", 5), 15*time.Minute, durationEnv("RIPPLEOPS_LOGIN_LOCK", 15*time.Minute))
	bootstrapInvite := env("RIPPLEOPS_BOOTSTRAP_INVITE", "RIPPLE-DEMO")
	bootstrapOrg := env("RIPPLEOPS_BOOTSTRAP_ORG", "Workspace")

	log := logging.New(logging.Config{
		Level:  env("RIPPLEOPS_LOG_LEVEL", "info"),
		Format: env("RIPPLEOPS_LOG_FORMAT", "json"),
	})
	slog.SetDefault(log)

	// The demo invite codes are published, so a real server must not accept them (see invites.go).
	production := authz.IsProduction()
	if err := checkBootstrapInvite(bootstrapInvite, production); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
	referralCode, referralNotice, err := referralFor(os.Getenv("RIPPLEOPS_REFERRAL_CODE"), production)
	if err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}
	if referralNotice != "" {
		log.Warn(referralNotice)
	}

	if err := authz.CheckSecrets(map[string]string{"RIPPLEOPS_JWT_SECRET": jwtSecret, "RIPPLEOPS_SERVICE_TOKEN": os.Getenv("RIPPLEOPS_SERVICE_TOKEN")}, map[string]int{"RIPPLEOPS_JWT_SECRET": 32}); err != nil {
		log.Error(err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, dsn)
	if err != nil {
		log.Error("auth store open failed", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	if days := intEnv("RIPPLEOPS_RUN_RETENTION_DAYS", 90); days > 0 && os.Getenv("RIPPLEOPS_RUN_RETENTION_DAYS") != "0" {
		go retainRuns(ctx, st, time.Duration(days)*24*time.Hour)
	}
	if err := st.BootstrapInvite(ctx, bootstrapInvite, bootstrapOrg); err != nil {
		log.Error("bootstrap invite failed", "error", err)
		os.Exit(1)
	}
	st.SetAlwaysAllowedInvite(referralCode)
	if production {
		// Close any unlimited code a previous run left in the database (the published default, or an older custom one).
		if n, err := st.RevokeOpenReferrals(ctx, referralCode); err != nil {
			log.Error("could not close old open invite codes", "error", err)
			os.Exit(1)
		} else if n > 0 {
			log.Warn("closed open invite codes left by an earlier run", "count", n)
		}
	}
	if err := st.EnsureAlwaysAllowedReferral(ctx, bootstrapOrg); err != nil {
		log.Error("open referral setup failed", "error", err)
		os.Exit(1)
	}
	// Never log the codes themselves: they are how people join the organisation.
	log.Info("auth invites ready", "referral_enabled", referralCode != "", "production", production)

	var oauthPendingMu sync.Mutex
	oauthPendingByState := map[string]oauthPending{}
	vault := &oauth.FileVault{Dir: env("RIPPLEOPS_SECRETS_DIR", oauth.DefaultVaultDir())}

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
		if err := ValidatePassword(body.Password, body.Email); err != nil {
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
		}, tokenTTL)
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
		if locked, wait := attempts.Locked(body.Email, time.Now()); locked {
			w.Header().Set("Retry-After", retryAfterText(wait))
			http.Error(w, "too many failed sign-ins; try again later", http.StatusTooManyRequests)
			return
		}
		u, org, err := st.Authenticate(r.Context(), body.Email, body.Password)
		if err != nil {
			if errors.Is(err, store.ErrForbidden) || errors.Is(err, store.ErrNotFound) {
				if attempts.Fail(body.Email, time.Now()) {
					slog.Warn("sign-in locked after repeated failures")
					auditLockout(r.Context(), st, body.Email)
				}
			}
			writeStoreErr(w, err)
			return
		}
		attempts.Success(body.Email)
		sk := org.StoreKey
		if sk == "" {
			sk = org.ID
		}
		token, err := authz.IssueJWT(jwtSecret, authz.Claims{
			UserID: u.ID, OrgID: u.OrgID, StoreKey: sk,
			Email: u.Email, Role: u.Role,
		}, tokenTTL)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		audit(r.Context(), st, &authz.Claims{UserID: u.ID, OrgID: u.OrgID}, "auth.login", u.ID, nil)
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
		org, err := st.GetOrgByID(r.Context(), c.OrgID)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		used, limit, storeKey, _ := st.SeatUsage(r.Context(), c.OrgID)
		// What the person may do, read live: the web app builds its screens from this, never from the role name.
		caps := capsOf(r.Context(), st, c, "")
		writeJSON(w, map[string]any{
			"user": u, "org": org, "claims": c,
			"seats":        map[string]any{"used": used, "limit": limit, "store_key": storeKey},
			"capabilities": caps.List(), "console": caps.Console(),
		})
	})

	registerGraphRoutes(mux, st, jwtSecret)
	registerAgentRoutes(mux, st, jwtSecret, modelsFromEnv())
	registerWorkflowRoutes(mux, st, jwtSecret)
	registerMemoryRoutes(mux, st, jwtSecret)
	registerAPIClientRoutes(mux, st, jwtSecret)
	registerAuditRoutes(mux, st, jwtSecret)
	registerRoleRoutes(mux, st, jwtSecret)

	// P8: OAuth browser consent — authorize URL + PKCE; tokens stay vault-backed (refs only).
	mux.HandleFunc("POST /v1/auth/oauth/{provider}/start", func(w http.ResponseWriter, r *http.Request) {
		// Signing a source in to RippleOps is managing sources, not something every member may do.
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
		if err != nil {
			writeCapErr(w, err)
			return
		}
		provider := strings.ToLower(r.PathValue("provider"))
		switch provider {
		case oauth.ProviderGoogle, oauth.ProviderSlack, oauth.ProviderAtlassian,
			oauth.ProviderMicrosoft, oauth.ProviderGitHub:
		default:
			http.Error(w, "unsupported provider", http.StatusBadRequest)
			return
		}
		var body struct {
			RedirectURI string   `json:"redirect_uri"`
			ConnectorID string   `json:"connector_id"`
			Scopes      []string `json:"scopes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.RedirectURI == "" {
			body.RedirectURI = env("RIPPLEOPS_OAUTH_REDIRECT_URI", "http://localhost:5173/app/knowledge/connectors")
		}
		state, err := oauth.RandomState()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		pkce, err := oauth.NewPKCE()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		life := oauth.AuthCodeLifecycle{Provider: provider, PKCE: &pkce}
		ref := oauth.CredentialRef{OrgID: c.OrgID, Provider: provider, Scopes: body.Scopes}
		authURL, err := life.AuthorizationURL(r.Context(), ref, body.RedirectURI, state)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		oauthPendingMu.Lock()
		oauthPendingByState[state] = oauthPending{
			OrgID: c.OrgID, Provider: provider, ConnectorID: body.ConnectorID,
			RedirectURI: body.RedirectURI, Verifier: pkce.Verifier, Expires: time.Now().Add(10 * time.Minute),
		}
		oauthPendingMu.Unlock()
		writeJSON(w, map[string]any{
			"authorize_url": authURL,
			"state":         state,
			"provider":      provider,
			"pkce":          true,
			"message":       "Open authorize_url in browser; callback stores secret_ref only",
		})
	})

	mux.HandleFunc("GET /v1/auth/oauth/{provider}/callback", func(w http.ResponseWriter, r *http.Request) {
		provider := strings.ToLower(r.PathValue("provider"))
		state := r.URL.Query().Get("state")
		code := r.URL.Query().Get("code")
		errParam := r.URL.Query().Get("error")
		if errParam != "" {
			http.Error(w, "oauth error: "+errParam, http.StatusBadRequest)
			return
		}
		if state == "" || code == "" {
			http.Error(w, "state and code required", http.StatusBadRequest)
			return
		}
		oauthPendingMu.Lock()
		pending, ok := oauthPendingByState[state]
		if ok {
			delete(oauthPendingByState, state)
		}
		oauthPendingMu.Unlock()
		if !ok || time.Now().After(pending.Expires) || pending.Provider != provider {
			http.Error(w, "invalid or expired oauth state", http.StatusBadRequest)
			return
		}
		secretRef := fmt.Sprintf("oauth_%s_%s", provider, state[:min(12, len(state))])
		ref := oauth.CredentialRef{
			OrgID: pending.OrgID, ConnectorID: pending.ConnectorID, Provider: provider,
			SecretRef: secretRef, Scopes: oauth.DefaultScopes(provider),
			Metadata: map[string]string{"code_verifier": pending.Verifier},
		}
		life := oauth.AuthCodeLifecycle{Provider: provider}
		tokens, err := life.ExchangeCode(r.Context(), ref, code, pending.RedirectURI)
		status := "active"
		metaObj := map[string]any{
			"connector_id": pending.ConnectorID, "pkce": pending.Verifier != "",
		}
		if err != nil {
			// Keep verifier path for offline retry; mark pending until secrets land.
			log.Warn("oauth exchange deferred", "provider", provider, "error", err)
			status = "pending_exchange"
			metaObj["status"] = status
			metaObj["exchange_error"] = err.Error()
		} else {
			if err := vault.Put(r.Context(), ref, tokens); err != nil {
				http.Error(w, "vault write failed: "+err.Error(), http.StatusInternalServerError)
				return
			}
			metaObj["status"] = status
			if !tokens.ExpiresAt.IsZero() {
				metaObj["expires_at"] = tokens.ExpiresAt.UTC().Format(time.RFC3339)
			}
		}
		meta, _ := json.Marshal(metaObj)
		var exp *time.Time
		if !tokens.ExpiresAt.IsZero() {
			t := tokens.ExpiresAt.UTC()
			exp = &t
		}
		if err := st.UpsertOAuthCredentialRef(r.Context(), store.OAuthCredentialRef{
			ID: "ocr-" + state[:min(16, len(state))], OrgID: pending.OrgID,
			Provider: provider, SecretRef: secretRef, Scopes: oauth.DefaultScopes(provider),
			ExpiresAt: exp, Metadata: meta,
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		ui := env("RIPPLEOPS_OAUTH_SUCCESS_URI", pending.RedirectURI)
		if ui == "" {
			writeJSON(w, map[string]any{"status": status, "secret_ref": secretRef, "provider": provider})
			return
		}
		u, err := url.Parse(ui)
		if err != nil {
			writeJSON(w, map[string]any{"status": status, "secret_ref": secretRef})
			return
		}
		q := u.Query()
		q.Set("oauth", status)
		q.Set("provider", provider)
		q.Set("secret_ref", secretRef)
		u.RawQuery = q.Encode()
		http.Redirect(w, r, u.String(), http.StatusFound)
	})

	mux.HandleFunc("GET /v1/auth/oauth/refs", func(w http.ResponseWriter, r *http.Request) {
		// Signing a source in to RippleOps is managing sources, not something every member may do.
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
		if err != nil {
			writeCapErr(w, err)
			return
		}
		refs, err := st.ListOAuthCredentialRefs(r.Context(), c.OrgID, r.URL.Query().Get("provider"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"refs": refs})
	})

	mux.HandleFunc("GET /v1/admin/users", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireCap(r, jwtSecret, st, authz.CapMembersManage)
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
		c, err := requireCap(r, jwtSecret, st, authz.CapMembersManage)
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
		c, err := requireCap(r, jwtSecret, st, authz.CapMembersManage)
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
		// The event records the role and limit, never the invite code (it is a credential for joining).
		audit(r.Context(), st, c, "invite.create", "", map[string]string{"role": inv.Role, "max_uses": strconv.Itoa(inv.MaxUses)})
		writeJSON(w, map[string]any{
			"invite":  inv,
			"message": "Give this code to teammates so they can register: " + inv.Code,
		})
	})

	mux.HandleFunc("GET /v1/admin/ingest-jobs", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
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
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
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
			if _, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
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

	// ADR-010 control plane: stage runs (service token or admin).
	mux.HandleFunc("POST /v1/internal/stage-runs", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			JobID          string          `json:"job_id"`
			OrgID          string          `json:"org_id"`
			ConnectorID    string          `json:"connector_id"`
			ExternalID     string          `json:"external_id"`
			SourceVersion  string          `json:"source_version"`
			Stage          string          `json:"stage"`
			Status         string          `json:"status"`
			IdempotencyKey string          `json:"idempotency_key"`
			Attempt        int             `json:"attempt"`
			Error          *string         `json:"error"`
			Detail         json.RawMessage `json:"detail"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.JobID == "" || body.OrgID == "" || body.Stage == "" || body.IdempotencyKey == "" {
			http.Error(w, "job_id, org_id, stage, idempotency_key required", http.StatusBadRequest)
			return
		}
		if body.Status == "" {
			body.Status = "running"
		}
		run, err := st.RecordStageRun(r.Context(), body.OrgID, body.JobID, body.ConnectorID, body.ExternalID,
			body.SourceVersion, body.Stage, body.Status, body.IdempotencyKey, body.Attempt, body.Error, body.Detail)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"stage_run": run})
	})

	mux.HandleFunc("GET /v1/admin/ingest-jobs/{id}/stages", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		runs, err := st.ListStageRunsForJob(r.Context(), c.OrgID, r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"stages": runs})
	})

	mux.HandleFunc("PUT /v1/internal/connectors/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			OrgID        string          `json:"org_id"`
			Provider     string          `json:"provider"`
			DisplayName  string          `json:"display_name"`
			Status       string          `json:"status"`
			Capabilities int64           `json:"capabilities"`
			Config       json.RawMessage `json:"config"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.OrgID == "" || body.Provider == "" {
			http.Error(w, "org_id and provider required", http.StatusBadRequest)
			return
		}
		if err := st.UpsertConnector(r.Context(), body.OrgID, r.PathValue("id"), body.Provider, body.DisplayName, body.Status, body.Capabilities, body.Config); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"status": "ok"})
	})

	mux.HandleFunc("PUT /v1/internal/connectors/{id}/cursor", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			Stream    string     `json:"stream"`
			Token     string     `json:"token"`
			Watermark *time.Time `json:"watermark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := st.SetCursor(r.Context(), r.PathValue("id"), body.Stream, body.Token, body.Watermark); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"status": "ok"})
	})

	mux.HandleFunc("POST /v1/internal/source-objects", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			OrgID         string          `json:"org_id"`
			ConnectorID   string          `json:"connector_id"`
			ExternalID    string          `json:"external_id"`
			SourceVersion string          `json:"source_version"`
			ContentHash   string          `json:"content_hash"`
			URI           string          `json:"uri"`
			MIMEType      string          `json:"mime_type"`
			Metadata      json.RawMessage `json:"metadata"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.OrgID == "" || body.ConnectorID == "" || body.ExternalID == "" {
			http.Error(w, "org_id, connector_id, external_id required", http.StatusBadRequest)
			return
		}
		if err := st.UpsertSourceObject(r.Context(), body.OrgID, body.ConnectorID, body.ExternalID,
			body.SourceVersion, body.ContentHash, body.URI, body.MIMEType, body.Metadata); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"status": "ok"})
	})

	// P2: durable stage queue — enqueue / claim / complete / fail / DLQ
	mux.HandleFunc("POST /v1/internal/stage-queue/enqueue", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			JobID          string          `json:"job_id"`
			OrgID          string          `json:"org_id"`
			ConnectorID    string          `json:"connector_id"`
			ExternalID     string          `json:"external_id"`
			SourceVersion  string          `json:"source_version"`
			Stage          string          `json:"stage"`
			IdempotencyKey string          `json:"idempotency_key"`
			NextStage      string          `json:"next_stage"`
			MaxAttempts    int             `json:"max_attempts"`
			Payload        json.RawMessage `json:"payload"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.JobID == "" || body.OrgID == "" || body.Stage == "" || body.IdempotencyKey == "" {
			http.Error(w, "job_id, org_id, stage, idempotency_key required", http.StatusBadRequest)
			return
		}
		run, err := st.EnqueueStage(r.Context(), body.OrgID, body.JobID, body.ConnectorID, body.ExternalID,
			body.SourceVersion, body.Stage, body.IdempotencyKey, body.Payload, body.NextStage, body.MaxAttempts)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"stage_run": run})
	})

	mux.HandleFunc("POST /v1/internal/stage-queue/claim", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body struct {
			Stage        string `json:"stage"`
			Owner        string `json:"owner"`
			Limit        int    `json:"limit"`
			LeaseSeconds int    `json:"lease_seconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.Stage == "" {
			http.Error(w, "stage required", http.StatusBadRequest)
			return
		}
		lease := time.Duration(body.LeaseSeconds) * time.Second
		runs, err := st.ClaimStages(r.Context(), body.Stage, body.Owner, body.Limit, lease)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if runs == nil {
			runs = []store.StageRun{}
		}
		writeJSON(w, map[string]any{"stages": runs})
	})

	mux.HandleFunc("POST /v1/internal/stage-queue/{id}/complete", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		id, err := parseInt64(r.PathValue("id"))
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		var body struct {
			Detail json.RawMessage `json:"detail"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		run, err := st.CompleteStage(r.Context(), id, body.Detail)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"stage_run": run})
	})

	mux.HandleFunc("POST /v1/internal/stage-queue/{id}/fail", func(w http.ResponseWriter, r *http.Request) {
		if err := requireServiceOrCap(r, jwtSecret, st, authz.CapSourcesManage); err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		id, err := parseInt64(r.PathValue("id"))
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		var body struct {
			Error          string          `json:"error"`
			Detail         json.RawMessage `json:"detail"`
			BackoffSeconds int             `json:"backoff_seconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		backoff := time.Duration(body.BackoffSeconds) * time.Second
		run, dead, err := st.FailStage(r.Context(), id, body.Error, body.Detail, backoff)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"stage_run": run, "dead_lettered": dead})
	})

	mux.HandleFunc("GET /v1/admin/dead-letters", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		items, err := st.ListDeadLetters(r.Context(), c.OrgID, 50)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"dead_letters": items})
	})

	mux.HandleFunc("POST /v1/admin/dead-letters/{id}/requeue", func(w http.ResponseWriter, r *http.Request) {
		c, err := requireCap(r, jwtSecret, st, authz.CapSourcesManage)
		if err != nil {
			http.Error(w, err.Error(), statusFor(err))
			return
		}
		id, err := parseInt64(r.PathValue("id"))
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		if err := st.RequeueDeadLetter(r.Context(), c.OrgID, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		audit(r.Context(), st, c, "ingest.requeue", strconv.FormatInt(id, 10), nil)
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

func parseInt64(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}

// requireServiceOrCap lets another RippleOps service in by its service token, or a person who holds the capability.
func requireServiceOrCap(r *http.Request, jwtSecret string, st any, cp authz.Capability) error {
	svc := env("RIPPLEOPS_SERVICE_TOKEN", "")
	tok := r.Header.Get(authz.HeaderServiceToken)
	if svc != "" && authz.Equal(tok, svc) {
		return nil
	}
	_, err := requireCap(r, jwtSecret, st, cp)
	return err
}

func claimsFrom(r *http.Request, secret string) (*authz.Claims, error) {
	tok := authz.BearerToken(r)
	if tok == "" {
		return nil, errors.New("unauthorized")
	}
	return authz.ParseJWT(secret, tok)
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

func durationEnv(k string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(k)); err == nil && d > 0 {
		return d
	}
	return def
}

func intEnv(k string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(k)); err == nil && n > 0 {
		return n
	}
	return def
}

// retainRuns deletes agent run history older than the retention period, now and every six hours.
// RIPPLEOPS_RUN_RETENTION_DAYS=0 keeps history forever. The period is the same for every organisation.
func retainRuns(ctx context.Context, st interface {
	PurgeRunsBefore(context.Context, time.Time) (int64, error)
}, keep time.Duration) {
	tick := time.NewTicker(6 * time.Hour)
	defer tick.Stop()
	for {
		if n, err := st.PurgeRunsBefore(ctx, time.Now().Add(-keep)); err != nil {
			slog.Warn("run retention failed", "error", err)
		} else if n > 0 {
			slog.Info("run history purged", "rows", n, "older_than", keep.String())
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
