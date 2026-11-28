package loader

import (
	"context"
	"testing"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

func TestLoaderStampsDecision(t *testing.T) {
	store := graph.NewMemoryStore("")
	if err := store.SeedDemo(context.Background()); err != nil {
		t.Fatal(err)
	}
	ld := &Loader{}
	bundle, err := ld.Retrieve(context.Background(), store, "demo", "pressure drop seal", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Decision == nil {
		t.Fatal("expected decision trace")
	}
	if bundle.Decision.OrgID != "demo" || bundle.Decision.Ranker == "" {
		t.Fatalf("%#v", bundle.Decision)
	}
	if len(bundle.Decision.Filters) == 0 || bundle.Decision.Filters[0] != "tenant:demo" {
		t.Fatalf("filters %#v", bundle.Decision.Filters)
	}
}
