package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
)

func TestRolesAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer st.Close()
	orgA, adminA := register(t, ctx, st, "rolesA")
	orgB, adminB := register(t, ctx, st, "rolesB")

	inv, err := st.CreateInvite(ctx, orgA, "operator", adminA, 1)
	if err != nil {
		t.Fatal(err)
	}
	res, err := st.Register(ctx, RegisterInput{Email: fmt.Sprintf("worker-%d@rippleops.local", time.Now().UnixNano()), Password: "e2e-pass-12", Name: "Worker", InviteCode: inv.Code})
	if err != nil {
		t.Fatal(err)
	}
	worker := res.User.ID

	// Presets exist and are right; the Admin preset grants everything.
	roles, err := st.ListRoles(ctx, orgA)
	if err != nil || len(roles) != 3 || roles[0].Preset != authz.PresetAdmin || roles[1].Preset != authz.PresetManager || roles[2].Preset != authz.PresetWorker {
		t.Fatalf("presets: %+v %v", roles, err)
	}
	if err := st.EnsurePresetRoles(ctx, orgA); err != nil {
		t.Fatal(err)
	}
	if again, _ := st.ListRoles(ctx, orgA); len(again) != 3 {
		t.Fatal("presets must be created once")
	}
	adminRole, managerRole, workerRole := roles[0], roles[1], roles[2]

	// Accounts from before roles were data fall back to their legacy role.
	a, err := st.Access(ctx, adminA)
	if err != nil || a.Role != nil || !a.Capabilities("").Has(authz.CapMembersManage) {
		t.Fatalf("legacy admin: %+v %v", a, err)
	}
	w, _ := st.Access(ctx, worker)
	if !w.Capabilities("").Has(authz.CapWorkOrders) || w.Capabilities("").Has(authz.CapSourcesManage) || w.Capabilities("").Console() {
		t.Fatalf("legacy operator is a worker: %v", w.Capabilities("").List())
	}

	// Assigning a role changes capabilities on the next read and keeps the legacy column in step.
	if err := st.AssignRole(ctx, orgA, worker, managerRole.ID); err != nil {
		t.Fatal(err)
	}
	w, _ = st.Access(ctx, worker)
	if w.Role == nil || w.Role.ID != managerRole.ID || !w.Capabilities("").Has(authz.CapSourcesManage) || w.Capabilities("").Has(authz.CapMembersManage) {
		t.Fatalf("manager: %+v", w)
	}
	if err := st.AssignRole(ctx, orgA, worker, workerRole.ID); err != nil {
		t.Fatal(err)
	}

	// Custom roles: create, duplicate name refused, update, cannot delete while in use, then delete.
	name, caps, err := ValidateRoleInput("Planner", []string{"ask", "activity_view", "conflicts_review"})
	if err != nil {
		t.Fatal(err)
	}
	planner, err := st.CreateRole(ctx, orgA, name, "plans the week", caps)
	if err != nil || planner.Preset != "" {
		t.Fatalf("%+v %v", planner, err)
	}
	if _, err := st.CreateRole(ctx, orgA, "planner", "", caps); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, _, err := ValidateRoleInput("x", []string{"superuser"}); err == nil {
		t.Fatal("unknown capability must be refused")
	}
	if err := st.AssignRole(ctx, orgA, worker, planner.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteRole(ctx, orgA, planner.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("delete in use: %v", err)
	}
	if err := st.DeleteRole(ctx, orgA, workerRole.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete preset: %v", err)
	}
	if err := st.AssignRole(ctx, orgA, worker, workerRole.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteRole(ctx, orgA, planner.ID); err != nil {
		t.Fatal(err)
	}

	// The Admin preset cannot be weakened.
	got, err := st.UpdateRole(ctx, orgA, adminRole.ID, "Owner", "", []authz.Capability{authz.CapAsk})
	if err != nil || got.Name != "Owner" || len(got.Capabilities) != len(authz.AllCapabilities) {
		t.Fatalf("admin preset: %+v %v", got, err)
	}

	// Overrides: grant sources in one graph only.
	g1, err := st.CreateGraph(ctx, orgA, fmt.Sprintf("Plant %d", time.Now().UnixNano()%100000), "", adminA)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetOverrides(ctx, orgA, worker, adminA, []authz.Override{
		{Capability: authz.CapSourcesManage, Granted: true, GraphID: g1.ID},
		{Capability: authz.CapWorkOrders, Granted: false},
	}); err != nil {
		t.Fatal(err)
	}
	w, _ = st.Access(ctx, worker)
	if !w.Capabilities(g1.ID).Has(authz.CapSourcesManage) || w.Capabilities(authz.DefaultGraphID).Has(authz.CapSourcesManage) || w.Capabilities("").Has(authz.CapWorkOrders) {
		t.Fatalf("overrides: g1=%v default=%v", w.Capabilities(g1.ID).List(), w.Capabilities(authz.DefaultGraphID).List())
	}

	// Another organisation's graph, person or role cannot be used.
	gB, err := st.CreateGraph(ctx, orgB, fmt.Sprintf("Other %d", time.Now().UnixNano()%100000), "", adminB)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetOverrides(ctx, orgA, worker, adminA, []authz.Override{{Capability: authz.CapAsk, Granted: true, GraphID: gB.ID}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("graph of another organisation: %v", err)
	}
	if err := st.SetOverrides(ctx, orgA, adminB, adminA, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("person of another organisation: %v", err)
	}
	if err := st.AssignRole(ctx, orgA, worker, func() string { r, _ := st.PresetRole(ctx, orgB, authz.PresetAdmin); return r.ID }()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("role of another organisation: %v", err)
	}
	if list, _ := st.ListAccess(ctx, orgB); len(list) != 1 {
		t.Fatalf("organisation B sees only its own people, got %d", len(list))
	}

	// Nobody can remove the last person who manages members.
	if err := st.AssignRole(ctx, orgA, adminA, workerRole.ID); !errors.Is(err, ErrLastManager) {
		t.Fatalf("demote the only admin: %v", err)
	}
	if err := st.SetOverrides(ctx, orgA, adminA, adminA, []authz.Override{{Capability: authz.CapMembersManage}}); !errors.Is(err, ErrLastManager) {
		t.Fatalf("remove the only admin's members_manage: %v", err)
	}
	if _, err := st.UpdateRole(ctx, orgA, managerRole.ID, "Manager", "", []authz.Capability{authz.CapMembersManage}); err != nil {
		t.Fatalf("a role may gain members_manage: %v", err)
	}
	if err := st.AssignRole(ctx, orgA, worker, managerRole.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AssignRole(ctx, orgA, adminA, workerRole.ID); err != nil {
		t.Fatalf("demoting is allowed once someone else manages members: %v", err)
	}
	if a, _ := st.Access(ctx, adminA); a.LegacyRole != "operator" {
		t.Fatalf("legacy column follows the role: %q", a.LegacyRole)
	}
}
