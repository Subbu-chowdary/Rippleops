package authz

import "testing"

func TestGraphStoreKey(t *testing.T) {
	cases := []struct {
		org, graph, want string
		ok               bool
	}{
		{"org-a", "default", "org-a", true},
		{"org-a", "g0123456789ab", "org-a--g0123456789ab", true},
		{"org-a", "../etc", "", false},
		{"org-a", "g0123456789AB", "", false}, // upper case is not a generated id
		{"org-a", "", "", false},
		{"", "g0123456789ab", "", false},
		{"a--b", "g0123456789ab", "", false}, // "--" inside an org key is ambiguous
	}
	for _, c := range cases {
		got, err := GraphStoreKey(c.org, c.graph)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("GraphStoreKey(%q,%q) = %q, %v; want %q ok=%v", c.org, c.graph, got, err, c.want, c.ok)
		}
	}
	long := make([]byte, 60)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := GraphStoreKey(string(long), "g0123456789ab"); err == nil {
		t.Error("a key longer than the directory-name limit must be rejected")
	}
}

func TestDifferentGraphsNeverShareAKey(t *testing.T) {
	a, _ := GraphStoreKey("org-a", "g000000000001")
	b, _ := GraphStoreKey("org-a", "g000000000002")
	d, _ := GraphStoreKey("org-a", "default")
	o, _ := GraphStoreKey("org-b", "g000000000001")
	seen := map[string]bool{}
	for _, k := range []string{a, b, d, o} {
		if seen[k] {
			t.Fatalf("duplicate store key %q", k)
		}
		seen[k] = true
	}
}

func TestGraphAccessMatrix(t *testing.T) {
	const g = "g0123456789ab"
	type tc struct {
		name              string
		userOrg, userRole string
		graphOrg, graph   string
		member, want      GraphRole
	}
	for _, c := range []tc{
		{"org admin administers any graph of their org", "o1", "admin", "o1", g, GraphNone, GraphAdmin},
		{"org admin cannot touch another org's graph", "o1", "admin", "o2", g, GraphAdmin, GraphNone},
		{"member keeps the role they were given", "o1", "viewer", "o1", g, GraphEditor, GraphEditor},
		{"non-member has no access to a private graph", "o1", "operator", "o1", g, GraphNone, GraphNone},
		{"everyone reads the default graph", "o1", "viewer", "o1", DefaultGraphID, GraphNone, GraphViewer},
		{"operators write to the default graph", "o1", "operator", "o1", DefaultGraphID, GraphNone, GraphEditor},
		{"default graph of another org is closed", "o1", "operator", "o2", DefaultGraphID, GraphEditor, GraphNone},
		{"no org on the token means no access", "", "admin", "", g, GraphAdmin, GraphNone},
		{"an unknown member role grants nothing", "o1", "viewer", "o1", g, GraphRole("owner"), GraphNone},
	} {
		if got := GraphAccess(c.userOrg, c.userRole, c.graphOrg, c.graph, c.member); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if GraphViewer.CanWrite() || !GraphEditor.CanWrite() || !GraphViewer.CanRead() || GraphNone.CanRead() {
		t.Error("role capabilities are wrong")
	}
}
