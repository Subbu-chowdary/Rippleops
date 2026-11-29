package main

import (
	"path/filepath"
	"testing"
)

func TestDirStoreSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	s1, err := newDirStore(root)
	if err != nil {
		t.Fatal(err)
	}
	p := proposal{ID: "prop-1", OrgID: "org-a", MachineCode: "LINE3-COMP", Assignee: "Ravi", Due: "today"}
	if err := s1.Put(p); err != nil {
		t.Fatal(err)
	}
	s2, err := newDirStore(root)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s2.Get("prop-1")
	if !ok || got.MachineCode != "LINE3-COMP" || got.OrgID != "org-a" {
		t.Fatalf("reload %#v ok=%v", got, ok)
	}
	if err := s2.SetConfirmed("prop-1", true); err != nil {
		t.Fatal(err)
	}
	got, _ = s2.Get("prop-1")
	if !got.Confirmed {
		t.Fatal("confirmed")
	}
	if s2.Count() != 1 {
		t.Fatalf("count %d path %s", s2.Count(), filepath.Join(root, "org-a"))
	}
}

func TestStoreListIsScopedToOrganisation(t *testing.T) {
	dir, _ := newDirStore(t.TempDir())
	for name, s := range map[string]ProposalStore{"memory": newMemoryStore(), "dir": dir} {
		_ = s.Put(proposal{ID: "a1", OrgID: "org-a", CreatedAt: "2026-11-29T10:00:00Z"})
		_ = s.Put(proposal{ID: "a2", OrgID: "org-a", CreatedAt: "2026-11-29T11:00:00Z"})
		_ = s.Put(proposal{ID: "b1", OrgID: "org-b"})
		got := sortedProposals(s.List("org-a"), 10)
		if len(got) != 2 || got[0].ID != "a2" || got[1].ID != "a1" {
			t.Fatalf("%s: want a2,a1 newest first, got %#v", name, got)
		}
		if n := len(s.List("org-zzz")); n != 0 {
			t.Fatalf("%s: unknown org must list nothing, got %d", name, n)
		}
		if n := len(s.List("../org-a")); n != 0 {
			t.Fatalf("%s: path traversal in org id must list nothing, got %d", name, n)
		}
	}
}
