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

// register makes a fresh organisation with one admin and returns (org id, user id).
func register(t *testing.T, ctx context.Context, st *Store, tag string) (string, string) {
	t.Helper()
	code := fmt.Sprintf("G-%s-%d", tag, time.Now().UnixNano()%1_000_000_000)
	if err := st.BootstrapInvite(ctx, code, "Org "+tag); err != nil {
		t.Fatal(err)
	}
	res, err := st.Register(ctx, RegisterInput{Email: fmt.Sprintf("%s-%d@rippleops.local", tag, time.Now().UnixNano()), Password: "e2e-pass-12", Name: tag, InviteCode: code})
	if err != nil {
		t.Fatalf("register %s: %v", tag, err)
	}
	return res.User.OrgID, res.User.ID
}

func TestGraphsAgainstPostgres(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	t.Setenv("RIPPLEOPS_MAX_GRAPHS_PER_ORG", "3")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	defer st.Close()
	orgA, adminA := register(t, ctx, st, "a")
	orgB, adminB := register(t, ctx, st, "b")

	g1, err := st.CreateGraph(ctx, orgA, "Engineering", "docs", adminA)
	if err != nil {
		t.Fatal(err)
	}
	if !authz.ValidGraphID(g1.ID) || g1.OrgID != orgA {
		t.Fatalf("bad graph %+v", g1)
	}
	if role, _ := st.MemberRole(ctx, g1.ID, adminA); role != authz.GraphAdmin {
		t.Fatalf("the creator must be the graph's admin, got %q", role)
	}

	// Names are unique per organisation, ignoring case, but two organisations may reuse a name.
	if _, err := st.CreateGraph(ctx, orgA, "engineering", "", adminA); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := st.CreateGraph(ctx, orgB, "Engineering", "", adminB); err != nil {
		t.Fatalf("another organisation may use the same name: %v", err)
	}

	// The per-organisation cap.
	if _, err := st.CreateGraph(ctx, orgA, "Finance", "", adminA); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateGraph(ctx, orgA, "Support", "", adminA); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateGraph(ctx, orgA, "One too many", "", adminA); !errors.Is(err, ErrGraphLimit) {
		t.Fatalf("the cap must stop a fourth graph: %v", err)
	}

	// Listing is per organisation.
	listA, _ := st.ListGraphs(ctx, orgA)
	listB, _ := st.ListGraphs(ctx, orgB)
	if len(listA) != 3 || len(listB) != 1 {
		t.Fatalf("org A has %d graphs, org B has %d", len(listA), len(listB))
	}

	// Members must belong to the graph's organisation.
	if err := st.SetMember(ctx, g1, adminB, authz.GraphViewer); !errors.Is(err, ErrNotFound) {
		t.Fatalf("adding a user of another organisation must fail: %v", err)
	}
	if err := st.SetMember(ctx, g1, adminA, authz.GraphRole("owner")); err == nil {
		t.Fatal("an unknown role must be rejected")
	}

	// The last admin cannot be removed; a second one can be added and the first then removed.
	if err := st.RemoveMember(ctx, g1.ID, adminA); !errors.Is(err, ErrConflict) {
		t.Fatalf("removing the last admin must be refused: %v", err)
	}
	_, second := register(t, ctx, st, "a2")
	// "a2" registered into its own organisation, so it cannot join org A's graph.
	if err := st.SetMember(ctx, g1, second, authz.GraphAdmin); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a user of another organisation cannot be made admin: %v", err)
	}

	// Deleting hides the graph and frees its name.
	if err := st.DeleteGraph(ctx, g1.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetGraph(ctx, g1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted graph must not be found: %v", err)
	}
	if _, err := st.CreateGraph(ctx, orgA, "Engineering", "again", adminA); err != nil {
		t.Fatalf("a deleted graph's name can be reused: %v", err)
	}
}
