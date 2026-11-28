package connector

import "testing"

func TestIdempotencyKey(t *testing.T) {
	got := IdempotencyKey("org1", "src", "doc-1", "v12", "ontology-1.0", StageChunk)
	want := "org1|src|doc-1|v12|ontology-1.0|document-chunk"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestCapabilityHas(t *testing.T) {
	c := CapDiscover | CapFetch
	if !c.Has(CapDiscover) || !c.Has(CapFetch) {
		t.Fatal("expected discover+fetch")
	}
	if c.Has(CapCDC) {
		t.Fatal("should not have CDC")
	}
}
