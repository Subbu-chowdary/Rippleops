package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

const maxActiveAPIClients = 50

// apiClientStore is what API keys need from the store. A fake implements it in tests.
type apiClientStore interface {
	graphStore
	GetAgent(ctx context.Context, id string) (store.Agent, error)
	GetOrgByID(ctx context.Context, id string) (*store.Org, error)
	CreateAPIClient(ctx context.Context, c store.APIClient) (store.APIClient, string, error)
	ListAPIClients(ctx context.Context, orgID string) ([]store.APIClient, error)
	RevokeAPIClient(ctx context.Context, orgID, id string) error
	VerifyAPIKey(ctx context.Context, key string) (store.APIClient, error)
}

type apiClientBody struct {
	Name    string   `json:"name"`
	GraphID string   `json:"graph_id"`
	AgentID string   `json:"agent_id"`
	Scopes  []string `json:"scopes"`
}

// registerAPIClientRoutes serves key management for organisation admins, and the internal check the gateway uses
// to turn a key into a tenant. A key belongs to one organisation, one graph and optionally one published agent.
func registerAPIClientRoutes(mux *http.ServeMux, st apiClientStore, jwtSecret string) {
	admin := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		if !can(r.Context(), st, c, authz.CapAPIKeys) {
			http.Error(w, "you do not have permission to manage API keys", http.StatusForbidden)
			return nil
		}
		return c
	}

	mux.HandleFunc("GET /v1/api-clients", func(w http.ResponseWriter, r *http.Request) {
		c := admin(w, r)
		if c == nil {
			return
		}
		list, err := st.ListAPIClients(r.Context(), c.OrgID)
		if err != nil {
			http.Error(w, "could not list keys", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]any{"clients": list})
	})

	mux.HandleFunc("POST /v1/api-clients", func(w http.ResponseWriter, r *http.Request) {
		c := admin(w, r)
		if c == nil {
			return
		}
		var b apiClientBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&b); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		b.Name = strings.Join(strings.Fields(b.Name), " ")
		if b.Name == "" || len([]rune(b.Name)) > 80 {
			http.Error(w, "name is required and must be at most 80 characters", http.StatusBadRequest)
			return
		}
		scopes, err := store.ValidateScopes(b.Scopes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if b.GraphID == "" {
			b.GraphID = authz.DefaultGraphID
		}
		if _, role, err := accessTo(r.Context(), st, c, b.GraphID); err != nil || !role.CanRead() {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		if b.AgentID != "" {
			a, err := st.GetAgent(r.Context(), b.AgentID)
			if err != nil || a.OrgID != c.OrgID {
				http.Error(w, "agent not found", http.StatusNotFound)
				return
			}
			switch {
			case a.Status != "published":
				http.Error(w, "publish the agent before giving a key access to it", http.StatusBadRequest)
				return
			case a.GraphID != b.GraphID:
				http.Error(w, "the agent works on a different graph from the one selected", http.StatusBadRequest)
				return
			case b.GraphID != authz.DefaultGraphID:
				http.Error(w, "keys for agents on a graph other than the default are not supported yet", http.StatusBadRequest)
				return
			}
		}
		existing, err := st.ListAPIClients(r.Context(), c.OrgID)
		if err != nil {
			http.Error(w, "could not create key", http.StatusInternalServerError)
			return
		}
		active := 0
		for _, x := range existing {
			if x.RevokedAt == nil {
				active++
			}
		}
		if active >= maxActiveAPIClients {
			http.Error(w, "too many active keys; revoke one first", http.StatusConflict)
			return
		}
		client, key, err := st.CreateAPIClient(r.Context(), store.APIClient{OrgID: c.OrgID, Name: b.Name, GraphID: b.GraphID, AgentID: b.AgentID, Scopes: scopes, CreatedBy: c.UserID})
		if err != nil {
			http.Error(w, "could not create key", http.StatusInternalServerError)
			return
		}
		// The event records the key's name, scopes and target, never the key or its hash.
		audit(r.Context(), st, c, "apikey.create", client.ID, map[string]string{"name": client.Name, "scopes": strings.Join(client.Scopes, " "), "graph_id": client.GraphID, "agent_id": client.AgentID})
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{"client": client, "key": key, "note": "Copy the key now. It is not shown again."})
	})

	mux.HandleFunc("DELETE /v1/api-clients/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := admin(w, r)
		if c == nil {
			return
		}
		if err := st.RevokeAPIClient(r.Context(), c.OrgID, r.PathValue("id")); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				http.Error(w, "key not found", http.StatusNotFound)
				return
			}
			http.Error(w, "could not revoke key", http.StatusInternalServerError)
			return
		}
		audit(r.Context(), st, c, "apikey.revoke", r.PathValue("id"), nil)
		w.WriteHeader(http.StatusNoContent)
	})

	// The gateway asks here what a key may do. Only the service token may ask, and every answer that is not a live
	// key looks the same, so the endpoint cannot be used to learn which keys ever existed.
	mux.HandleFunc("POST /v1/internal/api-keys/verify", func(w http.ResponseWriter, r *http.Request) {
		svc := env("RIPPLEOPS_SERVICE_TOKEN", "")
		if svc == "" || !authz.Equal(r.Header.Get(authz.HeaderServiceToken), svc) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var b struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&b); err != nil {
			http.Error(w, "invalid body", http.StatusBadRequest)
			return
		}
		invalid := func() { http.Error(w, "invalid key", http.StatusNotFound) }
		cl, err := st.VerifyAPIKey(r.Context(), strings.TrimSpace(b.Key))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				invalid()
				return
			}
			http.Error(w, "could not verify key", http.StatusInternalServerError)
			return
		}
		org, err := st.GetOrgByID(r.Context(), cl.OrgID)
		if err != nil {
			invalid()
			return
		}
		orgKey := org.StoreKey
		if orgKey == "" {
			orgKey = org.ID
		}
		if cl.GraphID != authz.DefaultGraphID {
			if g, err := st.GetGraph(r.Context(), cl.GraphID); err != nil || g.OrgID != cl.OrgID {
				invalid() // the graph was deleted: the key is dead
				return
			}
		}
		storeKey, err := authz.GraphStoreKey(orgKey, cl.GraphID)
		if err != nil {
			invalid()
			return
		}
		out := map[string]any{"client_id": cl.ID, "org_id": cl.OrgID, "graph_id": cl.GraphID, "store_key": storeKey, "scopes": cl.Scopes, "agent_ok": true}
		if cl.AgentID != "" {
			a, err := st.GetAgent(r.Context(), cl.AgentID)
			if err != nil || a.OrgID != cl.OrgID || a.Status != "published" || a.GraphID != cl.GraphID {
				out["agent_ok"] = false // fail closed: the gateway refuses requests until an admin fixes the key
			} else {
				out["agent"] = map[string]any{"id": a.ID, "name": a.Name, "tools": a.Tools}
			}
		}
		writeJSON(w, out)
	})
}
