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
