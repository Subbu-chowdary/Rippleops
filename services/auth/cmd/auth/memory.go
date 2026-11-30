package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/redact"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// memoryStore is what personal memory needs from the store. A fake implements it in tests.
type memoryStore interface {
	GetMemorySettings(ctx context.Context, userID string) (store.MemorySettings, error)
	SetMemoryEnabled(ctx context.Context, userID string, enabled bool) (store.MemorySettings, error)
	ListMemories(ctx context.Context, userID string) ([]store.Memory, error)
	AddMemory(ctx context.Context, userID, kind, text string) (store.Memory, error)
	DeleteMemory(ctx context.Context, userID, id string) error
	DeleteAllMemories(ctx context.Context, userID string) (int64, error)
}

var memoryKinds = map[string]bool{"preference": true, "working_style": true, "shortcut": true}

// registerMemoryRoutes serves "what the assistant remembers about me". Everything here is about the signed-in
// person only: the user id comes from the token, never from the request, so nobody (including an organisation
// admin) can read or change another person's memory through these routes.
func registerMemoryRoutes(mux *http.ServeMux, st memoryStore, jwtSecret string) {
	me := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.UserID == "" || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		return c
	}
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, store.ErrNotFound):
			http.Error(w, "not found", http.StatusNotFound)
		case errors.Is(err, store.ErrMemoryFull):
			http.Error(w, "personal memory is full; delete something first", http.StatusConflict)
		default:
			http.Error(w, "could not use personal memory", http.StatusInternalServerError)
		}
	}

	mux.HandleFunc("GET /v1/me/memory", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		set, err := st.GetMemorySettings(r.Context(), c.UserID)
		if err != nil {
			fail(w, err)
			return
		}
		items, err := st.ListMemories(r.Context(), c.UserID)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"enabled": set.Enabled, "consented_at": set.ConsentedAt, "items": items, "max_items": store.MaxMemories, "max_chars": store.MaxMemoryChars})
	})

	// What the assistant may use right now: nothing unless the person has turned memory on.
	mux.HandleFunc("GET /v1/me/memory/context", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		out := []string{}
		if set, err := st.GetMemorySettings(r.Context(), c.UserID); err == nil && set.Enabled {
			if items, err := st.ListMemories(r.Context(), c.UserID); err == nil {
				for _, m := range items {
					out = append(out, m.Text)
				}
			}
		}
		writeJSON(w, map[string]any{"items": out})
	})

	mux.HandleFunc("PUT /v1/me/memory/settings", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		set, err := st.SetMemoryEnabled(r.Context(), c.UserID, body.Enabled)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, set)
	})

	mux.HandleFunc("POST /v1/me/memory", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		var body struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		if body.Kind == "" {
			body.Kind = "preference"
		}
		text := store.CleanMemoryText(body.Text)
		switch {
		case !memoryKinds[body.Kind]:
			http.Error(w, "kind must be preference, working_style or shortcut", http.StatusBadRequest)
			return
		case text == "":
			http.Error(w, "write what to remember", http.StatusBadRequest)
			return
		case utf8.RuneCountInString(text) > store.MaxMemoryChars:
			http.Error(w, "too long: keep it under 300 characters", http.StatusBadRequest)
			return
		}
		if fs := redact.Find(text); len(fs) > 0 {
			http.Error(w, "that looks like it contains a "+string(fs[0].Kind)+"; personal memory is for preferences, not personal data or secrets", http.StatusBadRequest)
			return
		}
		set, err := st.GetMemorySettings(r.Context(), c.UserID)
		if err != nil {
			fail(w, err)
			return
		}
		if !set.Enabled {
			http.Error(w, "turn on personal memory first", http.StatusConflict)
			return
		}
		m, err := st.AddMemory(r.Context(), c.UserID, body.Kind, text)
		if err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, m)
	})

	mux.HandleFunc("DELETE /v1/me/memory/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		if err := st.DeleteMemory(r.Context(), c.UserID, strings.TrimSpace(r.PathValue("id"))); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("DELETE /v1/me/memory", func(w http.ResponseWriter, r *http.Request) {
		c := me(w, r)
		if c == nil {
			return
		}
		n, err := st.DeleteAllMemories(r.Context(), c.UserID)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"deleted": n})
	})
}
