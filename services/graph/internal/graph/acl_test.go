package graph

import "testing"

func TestPrincipalAllowed(t *testing.T) {
	if !PrincipalAllowed(nil, []string{"u1"}) {
		t.Fatal("empty chunk principals should allow")
	}
	if !PrincipalAllowed([]string{"*"}, []string{"u1"}) {
		t.Fatal("* should allow")
	}
	if !PrincipalAllowed([]string{"u1", "g-eng"}, []string{"u1"}) {
		t.Fatal("intersection should allow")
	}
	if PrincipalAllowed([]string{"hr-only"}, []string{"u1"}) {
		t.Fatal("should deny without intersection")
	}
	if PrincipalAllowed([]string{"hr-only"}, nil) {
		t.Fatal("caller without principals should deny restricted chunks")
	}
}
