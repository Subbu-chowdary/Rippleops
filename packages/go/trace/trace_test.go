package trace

import "testing"

func TestRingRecordRecent(t *testing.T) {
	r := NewRing(3)
	r.Record(Event{ID: "1", Kind: "propose"})
	r.Record(Event{ID: "2", Kind: "confirm"})
	r.Record(Event{ID: "3", Kind: "confirm"})
	r.Record(Event{ID: "4", Kind: "refuse"})
	if r.Len() != 3 {
		t.Fatalf("len %d", r.Len())
	}
	got := r.Recent(2)
	if len(got) != 2 || got[0].ID != "3" || got[1].ID != "4" {
		t.Fatalf("%#v", got)
	}
}

func TestRetrievalDecision(t *testing.T) {
	d := RetrievalDecision("org-a", "rust", false, []string{"c1", "c2"}, "tenant:org-a")
	if d.OrgID != "org-a" || d.Ranker != "rust" || len(d.WhySelected) != 2 {
		t.Fatalf("%#v", d)
	}
}
