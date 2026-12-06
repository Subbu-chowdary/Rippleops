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

// graphStore is the part of the store the graph endpoints use. A fake implements it in tests.
type graphStore interface {
	CreateGraph(ctx context.Context, orgID, name, description, createdBy string) (store.Graph, error)
	GetGraph(ctx context.Context, id string) (store.Graph, error)
	ListGraphs(ctx context.Context, orgID string) ([]store.Graph, error)
	DeleteGraph(ctx context.Context, id string) error
	MemberRole(ctx context.Context, graphID, userID string) (authz.GraphRole, error)
	MemberRoles(ctx context.Context, userID string) (map[string]authz.GraphRole, error)
	ListMembers(ctx context.Context, graphID string) ([]store.GraphMember, error)
	SetMember(ctx context.Context, g store.Graph, userID string, role authz.GraphRole) error
	RemoveMember(ctx context.Context, graphID, userID string) error
}

type graphView struct {
	store.Graph
	Role string `json:"role"`
}

func claimsKey(c *authz.Claims) string {
	if c.StoreKey != "" {
		return c.StoreKey
	}
	return c.OrgID
}

// accessTo resolves one graph and the caller's role in it. A graph the caller cannot see is reported as not found,
// never as forbidden, so ids of other organisations' graphs cannot be probed.
func accessTo(ctx context.Context, st graphStore, c *authz.Claims, graphID string) (store.Graph, authz.GraphRole, error) {
	if !authz.ValidGraphID(graphID) {
		return store.Graph{}, authz.GraphNone, store.ErrNotFound
	}
	if graphID == authz.DefaultGraphID {
		return store.DefaultGraph(c.OrgID), authz.GraphAccess(c.OrgID, orgRole(ctx, st, c), c.OrgID, graphID, authz.GraphNone), nil
	}
	g, err := st.GetGraph(ctx, graphID)
	if err != nil {
		return store.Graph{}, authz.GraphNone, err
	}
	member, err := st.MemberRole(ctx, g.ID, c.UserID)
	if err != nil {
		return store.Graph{}, authz.GraphNone, err
	}
	role := authz.GraphAccess(c.OrgID, orgRole(ctx, st, c), g.OrgID, g.ID, member)
	if !role.CanRead() {
		return store.Graph{}, authz.GraphNone, store.ErrNotFound
	}
	return g, role, nil
}

func graphErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "graph not found", http.StatusNotFound)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, store.ErrGraphLimit):
		http.Error(w, err.Error(), http.StatusForbidden)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func registerGraphRoutes(mux *http.ServeMux, st graphStore, jwtSecret string) {
	claims := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		return c
	}

	// The graphs this user can open: the default graph, plus every graph they administer or were added to.
	mux.HandleFunc("GET /v1/graphs", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		all, err := st.ListGraphs(r.Context(), c.OrgID)
		if err != nil {
			graphErr(w, err)
			return
		}
		roles, err := st.MemberRoles(r.Context(), c.UserID)
		if err != nil {
			graphErr(w, err)
			return
		}
		def := store.DefaultGraph(c.OrgID)
		orgR := orgRole(r.Context(), st, c)
		out := []graphView{{Graph: def, Role: string(authz.GraphAccess(c.OrgID, orgR, c.OrgID, def.ID, authz.GraphNone))}}
		for _, g := range all {
			if role := authz.GraphAccess(c.OrgID, orgR, g.OrgID, g.ID, roles[g.ID]); role.CanRead() {
				out = append(out, graphView{Graph: g, Role: string(role)})
			}
		}
		writeJSON(w, map[string]any{"graphs": out})
	})

	// Only organisation admins create graphs. The creator becomes the graph's admin.
	mux.HandleFunc("POST /v1/graphs", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		if !can(r.Context(), st, c, authz.CapGraphsManage) {
			http.Error(w, "you do not have permission to create graphs", http.StatusForbidden)
			return
		}
		var body struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		g, err := st.CreateGraph(r.Context(), c.OrgID, body.Name, body.Description, c.UserID)
		if err != nil {
			if errors.Is(err, store.ErrConflict) {
				http.Error(w, "a graph with that name already exists", http.StatusConflict)
				return
			}
			graphErr(w, err)
			return
		}
		audit(r.Context(), st, c, "graph.create", g.ID, map[string]string{"name": g.Name})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, graphView{Graph: g, Role: string(authz.GraphAdmin)})
	})

	// The gateway calls this with the user's own token before it lets a request touch a graph's store.
	mux.HandleFunc("GET /v1/graphs/{id}/access", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		g, role, err := accessTo(r.Context(), st, c, r.PathValue("id"))
		if err != nil {
			graphErr(w, err)
			return
		}
		key, err := authz.GraphStoreKey(claimsKey(c), g.ID)
		if err != nil {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		writeJSON(w, map[string]any{"graph_id": g.ID, "store_key": key, "role": string(role), "can_write": role.CanWrite()})
	})

	mux.HandleFunc("GET /v1/graphs/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		g, role, err := accessTo(r.Context(), st, c, r.PathValue("id"))
		if err != nil {
			graphErr(w, err)
			return
		}
		writeJSON(w, graphView{Graph: g, Role: string(role)})
	})

	mux.HandleFunc("DELETE /v1/graphs/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		g, role, err := accessTo(r.Context(), st, c, r.PathValue("id"))
		if err != nil {
			graphErr(w, err)
			return
		}
		if g.IsDefault {
			http.Error(w, "the default graph cannot be deleted", http.StatusBadRequest)
			return
		}
		if role != authz.GraphAdmin {
			http.Error(w, "graph admin required", http.StatusForbidden)
			return
		}
		if err := st.DeleteGraph(r.Context(), g.ID); err != nil {
			graphErr(w, err)
			return
		}
		audit(r.Context(), st, c, "graph.delete", g.ID, map[string]string{"name": g.Name})
		w.WriteHeader(http.StatusNoContent)
	})

	admin := func(w http.ResponseWriter, r *http.Request) (*authz.Claims, store.Graph, bool) {
		c := claims(w, r)
		if c == nil {
			return nil, store.Graph{}, false
		}
		g, role, err := accessTo(r.Context(), st, c, r.PathValue("id"))
		if err != nil {
			graphErr(w, err)
			return nil, store.Graph{}, false
		}
		if g.IsDefault {
			http.Error(w, "the default graph is open to the whole organisation; it has no member list", http.StatusBadRequest)
			return nil, store.Graph{}, false
		}
		if role != authz.GraphAdmin {
			http.Error(w, "graph admin required", http.StatusForbidden)
			return nil, store.Graph{}, false
		}
		return c, g, true
	}

	mux.HandleFunc("GET /v1/graphs/{id}/members", func(w http.ResponseWriter, r *http.Request) {
		if _, g, ok := admin(w, r); ok {
			ms, err := st.ListMembers(r.Context(), g.ID)
			if err != nil {
				graphErr(w, err)
				return
			}
			if ms == nil {
				ms = []store.GraphMember{}
			}
			writeJSON(w, map[string]any{"members": ms})
		}
	})
	mux.HandleFunc("PUT /v1/graphs/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		c, g, ok := admin(w, r)
		if !ok {
			return
		}
		var body struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		member := strings.TrimSpace(r.PathValue("userId"))
		if err := st.SetMember(r.Context(), g, member, authz.GraphRole(body.Role)); err != nil {
			graphErr(w, err)
			return
		}
		audit(r.Context(), st, c, "graph.member.set", member, map[string]string{"graph_id": g.ID, "role": body.Role})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /v1/graphs/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		c, g, ok := admin(w, r)
		if !ok {
			return
		}
		if err := st.RemoveMember(r.Context(), g.ID, r.PathValue("userId")); err != nil {
			graphErr(w, err)
			return
		}
		audit(r.Context(), st, c, "graph.member.remove", r.PathValue("userId"), map[string]string{"graph_id": g.ID})
		w.WriteHeader(http.StatusNoContent)
	})
}
