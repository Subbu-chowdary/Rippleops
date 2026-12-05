package store

import (
	"strings"
	"testing"
)

func TestKeysAreRandomPrefixedAndOnlyTheirHashIsStored(t *testing.T) {
	a, pa, _ := NewKey()
	b, _, _ := NewKey()
	if a == b || !strings.HasPrefix(a, KeyPrefix) || len(a) != len(KeyPrefix)+64 || !strings.HasPrefix(a, pa) || len(pa) >= len(a) {
		t.Fatalf("%q %q", a, pa)
	}
	if HashKey(a) == a || HashKey(a) != HashKey(string([]byte(a))) || HashKey(a) == HashKey(b) || strings.Contains(HashKey(a), a[len(KeyPrefix):]) {
		t.Fatal("hash must be deterministic, different per key and not contain the key")
	}
}

func TestScopes(t *testing.T) {
	got, err := ValidateScopes([]string{" Search ", "chat", "SEARCH"})
	if err != nil || len(got) != 2 || got[0] != "search" || got[1] != "chat" {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range [][]string{nil, {}, {"admin"}, {"search", "write"}} {
		if _, err := ValidateScopes(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
