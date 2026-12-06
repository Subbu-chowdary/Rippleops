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

// roleStore is what the roles, people and access endpoints need; the real store implements it.
type roleStore interface {
	accessReader
	ListRoles(ctx context.Context, orgID string) ([]store.Role, error)
	GetRole(ctx context.Context, orgID, id string) (store.Role, error)
	CreateRole(ctx context.Context, orgID, name, description string, caps []authz.Capability) (store.Role, error)
	UpdateRole(ctx context.Context, orgID, id, name, description string, caps []authz.Capability) (store.Role, error)
	DeleteRole(ctx context.Context, orgID, id string) error
	AssignRole(ctx context.Context, orgID, userID, roleID string) error
	SetOverrides(ctx context.Context, orgID, userID, by string, overrides []authz.Override) error
	ListAccess(ctx context.Context, orgID string) ([]store.UserAccess, error)
}

var _ roleStore = (*store.Store)(nil)

// capabilityView is what the web app and the gateway read: what the caller may do, everywhere and in one graph.
type capabilityView struct {
	Capabilities []authz.Capability `json:"capabilities"`
	Console      bool               `json:"console"`
	GraphID      string             `json:"graph_id,omitempty"`
}

func viewOf(s authz.CapSet, graphID string) capabilityView {
	return capabilityView{Capabilities: s.List(), Console: s.Console(), GraphID: graphID}
}

// personView is one row of the members screen.
type personView struct {
	store.UserAccess
	Effective []authz.Capability `json:"effective"`
	Console   bool               `json:"console"`
}

func rolesErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, store.ErrLastManager):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, "a role with that name exists, or the role is still assigned to someone", http.StatusConflict)
	case errors.Is(err, store.ErrForbidden):
		http.Error(w, "built-in roles cannot be deleted", http.StatusForbidden)
	default:
		http.Error(w, "the change could not be saved", http.StatusBadRequest)
	}
}

func registerRoleRoutes(mux *http.ServeMux, st roleStore, jwtSecret string) {
	// What the caller may do. graph_id narrows to one graph (the per-graph overrides apply); without it, the answer is
	// for outside any graph. The gateway asks this on behalf of every request (cached briefly), so it must stay cheap.
	mux.HandleFunc("GET /v1/auth/capabilities", func(w http.ResponseWriter, r *http.Request) {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		g := strings.TrimSpace(r.URL.Query().Get("graph_id"))
		if g != "" && !authz.ValidGraphID(g) {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		writeJSON(w, viewOf(capsOf(r.Context(), st, c, g), g))
	})

	manager := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := requireCap(r, jwtSecret, st, authz.CapMembersManage)
		if err != nil {
			writeCapErr(w, err)
			return nil
		}
		return c
	}

	mux.HandleFunc("GET /v1/admin/capabilities", func(w http.ResponseWriter, r *http.Request) {
		if manager(w, r) == nil {
			return
		}
		writeJSON(w, map[string]any{"capabilities": authz.AllCapabilities})
	})

	mux.HandleFunc("GET /v1/admin/roles", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		roles, err := st.ListRoles(r.Context(), c.OrgID)
		if err != nil {
			rolesErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"roles": roles})
	})

	type roleBody struct {
		Name         string   `json:"name"`
		Description  string   `json:"description"`
		Capabilities []string `json:"capabilities"`
	}
	readRole := func(w http.ResponseWriter, r *http.Request) (string, string, []authz.Capability, bool) {
		var b roleBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&b); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return "", "", nil, false
		}
		name, caps, err := store.ValidateRoleInput(b.Name, b.Capabilities)
		if err != nil || len(b.Description) > 300 {
			http.Error(w, "a role needs a name of 1 to 60 characters, known capabilities and a description of up to 300 characters", http.StatusBadRequest)
			return "", "", nil, false
		}
		return name, b.Description, caps, true
	}

	mux.HandleFunc("POST /v1/admin/roles", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		name, desc, caps, ok := readRole(w, r)
		if !ok {
			return
		}
		role, err := st.CreateRole(r.Context(), c.OrgID, name, desc, caps)
		if err != nil {
			rolesErr(w, err)
			return
		}
		audit(r.Context(), st, c, "role.create", role.ID, map[string]string{"name": role.Name})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, role)
	})

	mux.HandleFunc("PUT /v1/admin/roles/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		name, desc, caps, ok := readRole(w, r)
		if !ok {
			return
		}
		role, err := st.UpdateRole(r.Context(), c.OrgID, r.PathValue("id"), name, desc, caps)
		if err != nil {
			rolesErr(w, err)
			return
		}
		audit(r.Context(), st, c, "role.update", role.ID, map[string]string{"name": role.Name, "capabilities": joinCaps(role.Capabilities)})
		writeJSON(w, role)
	})

	mux.HandleFunc("DELETE /v1/admin/roles/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		if err := st.DeleteRole(r.Context(), c.OrgID, r.PathValue("id")); err != nil {
			rolesErr(w, err)
			return
		}
		audit(r.Context(), st, c, "role.delete", r.PathValue("id"), nil)
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /v1/admin/access", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		people, err := st.ListAccess(r.Context(), c.OrgID)
		if err != nil {
			rolesErr(w, err)
			return
		}
		out := make([]personView, 0, len(people))
		for _, p := range people {
			eff := p.Capabilities("")
			out = append(out, personView{UserAccess: p, Effective: eff.List(), Console: eff.Console()})
		}
		writeJSON(w, map[string]any{"people": out})
	})

	mux.HandleFunc("PUT /v1/admin/users/{id}/role", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		var b struct {
			RoleID string `json:"role_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&b); err != nil || strings.TrimSpace(b.RoleID) == "" {
			http.Error(w, "role_id is required", http.StatusBadRequest)
			return
		}
		target := r.PathValue("id")
		if target == c.UserID {
			role, err := st.GetRole(r.Context(), c.OrgID, b.RoleID)
			if err != nil {
				rolesErr(w, err)
				return
			}
			a, err := st.Access(r.Context(), c.UserID)
			if err != nil {
				rolesErr(w, err)
				return
			}
			a.Role = &role
			if !a.Capabilities("").Has(authz.CapMembersManage) {
				http.Error(w, "you cannot take away your own right to manage members; ask another admin", http.StatusConflict)
				return
			}
		}
		if err := st.AssignRole(r.Context(), c.OrgID, target, b.RoleID); err != nil {
			rolesErr(w, err)
			return
		}
		audit(r.Context(), st, c, "member.role.set", target, map[string]string{"role_id": b.RoleID})
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("PUT /v1/admin/users/{id}/capabilities", func(w http.ResponseWriter, r *http.Request) {
		c := manager(w, r)
		if c == nil {
			return
		}
		var b struct {
			Overrides []authz.Override `json:"overrides"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&b); err != nil || len(b.Overrides) > 500 {
			http.Error(w, "invalid overrides", http.StatusBadRequest)
			return
		}
		for _, o := range b.Overrides {
			if !o.Capability.Valid() || (o.GraphID != "" && !authz.ValidGraphID(o.GraphID)) {
				http.Error(w, "unknown capability or graph", http.StatusBadRequest)
				return
			}
		}
		target := r.PathValue("id")
		if target == c.UserID {
			a, err := st.Access(r.Context(), c.UserID)
			if err != nil {
				rolesErr(w, err)
				return
			}
			a.Overrides = b.Overrides
			if !a.Capabilities("").Has(authz.CapMembersManage) {
				http.Error(w, "you cannot take away your own right to manage members; ask another admin", http.StatusConflict)
				return
			}
		}
		if err := st.SetOverrides(r.Context(), c.OrgID, target, c.UserID, b.Overrides); err != nil {
			rolesErr(w, err)
			return
		}
		audit(r.Context(), st, c, "member.capabilities.set", target, map[string]string{"overrides": overridesSummary(b.Overrides)})
		w.WriteHeader(http.StatusNoContent)
	})
}

func joinCaps(cs []authz.Capability) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = string(c)
	}
	return strings.Join(parts, ",")
}

// overridesSummary is a short, non-sensitive description for the audit trail, for example "+sources_manage@g1,-work_orders".
func overridesSummary(os []authz.Override) string {
	parts := make([]string, 0, len(os))
	for _, o := range os {
		p := "-"
		if o.Granted {
			p = "+"
		}
		p += string(o.Capability)
		if o.GraphID != "" {
			p += "@" + o.GraphID
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, ",")
}
