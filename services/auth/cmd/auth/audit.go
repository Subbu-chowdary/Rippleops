package main

import (
	"context"
	"encoding/csv"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// auditWriter is the part of the store that records events. Handlers take their own store interfaces, so recording is
// an optional capability found with a type assertion: the real store has it, and a test fake gets it only when the
// test is about the audit trail.
type auditWriter interface {
	RecordAudit(ctx context.Context, in store.AuditInput) error
}

// audit records one event for the signed-in user's organisation. It never fails the action it describes: if the
// write fails it is logged and the request carries on. It uses its own short deadline and does not stop when the
// client disconnects, so an action that happened is not lost from the trail because the browser closed early.
//
// Record what happened, never the content: ids, names of things admins create, roles, scopes. Never passwords, tokens,
// API keys, memory text, questions or answers (store.CleanAuditDetail drops those names and redacts personal data even if
// a caller passes them).
func audit(ctx context.Context, st any, c *authz.Claims, action, target string, detail map[string]string) {
	w, ok := st.(auditWriter)
	if !ok || c == nil {
		return
	}
	d := map[string]string{}
	for k, v := range detail {
		d[k] = v
	}
	if target != "" {
		d["target"] = target
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := w.RecordAudit(cctx, store.AuditInput{OrgID: c.OrgID, UserID: c.UserID, Action: action, Detail: d}); err != nil {
		slog.Warn("audit write failed", "action", action, "error", err)
	}
}

// auditStore is what the read endpoints need.
type auditStore interface {
	ListAudit(ctx context.Context, orgID string, limit int, beforeID int64, action string) ([]store.AuditEvent, error)
	ExportAudit(ctx context.Context, orgID string, from, to time.Time, limit int) ([]store.AuditEvent, error)
}

// registerAuditRoutes serves the audit trail to organisation admins. The organisation is always the one in the
// caller's token, so one organisation's events cannot be read through another's.
func registerAuditRoutes(mux *http.ServeMux, st auditStore, jwtSecret string) {
	admin := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		if !can(r.Context(), st, c, authz.CapAuditView) {
			http.Error(w, "you do not have permission to read the audit trail", http.StatusForbidden)
			return nil
		}
		return c
	}

	// GET /v1/audit-events?limit=50&before=<id>&action=agent.create : newest first; pass the last id as before for the next page.
	mux.HandleFunc("GET /v1/audit-events", func(w http.ResponseWriter, r *http.Request) {
		c := admin(w, r)
		if c == nil {
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		action := strings.TrimSpace(r.URL.Query().Get("action"))
		events, err := st.ListAudit(r.Context(), c.OrgID, limit, before, action)
		if err != nil {
			http.Error(w, "could not read the audit trail", http.StatusInternalServerError)
			return
		}
		next := int64(0)
		if len(events) > 0 {
			next = events[len(events)-1].ID
		}
		writeJSON(w, map[string]any{"events": events, "next_before": next})
	})

	// GET /v1/audit-events/export?from=YYYY-MM-DD&to=YYYY-MM-DD : CSV, default last 90 days. Cells that start with = + - @
	// are prefixed so a spreadsheet will not run them as formulas.
	mux.HandleFunc("GET /v1/audit-events/export", func(w http.ResponseWriter, r *http.Request) {
		c := admin(w, r)
		if c == nil {
			return
		}
		to := time.Now().UTC().Add(time.Minute)
		from := to.AddDate(0, 0, -90)
		if v := r.URL.Query().Get("from"); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				http.Error(w, "from must be YYYY-MM-DD", http.StatusBadRequest)
				return
			}
			from = t
		}
		if v := r.URL.Query().Get("to"); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				http.Error(w, "to must be YYYY-MM-DD", http.StatusBadRequest)
				return
			}
			to = t.AddDate(0, 0, 1)
		}
		events, err := st.ExportAudit(r.Context(), c.OrgID, from, to, 10000)
		if err != nil {
			http.Error(w, "could not read the audit trail", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="audit-events.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"time", "user", "action", "detail"})
		for _, e := range events {
			_ = cw.Write([]string{e.CreatedAt.UTC().Format(time.RFC3339), csvSafe(e.UserID), e.Action, csvSafe(string(e.Detail))})
		}
		cw.Flush()
	})
}

// lockoutAuditStore is what recording a sign-in lockout needs.
type lockoutAuditStore interface {
	GetUserByEmail(ctx context.Context, email string) (*store.User, error)
}

// auditLockout records that an account was locked after repeated failed sign-ins. It finds the account's organisation so
// the event shows up in that organisation's trail, and records no address or password.
func auditLockout(ctx context.Context, st lockoutAuditStore, email string) {
	u, err := st.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || u == nil {
		return // no such account: nothing of any organisation's to record
	}
	audit(ctx, st, &authz.Claims{UserID: u.ID, OrgID: u.OrgID}, "auth.lockout", u.ID, map[string]string{"reason": "too many failed sign-ins"})
}
