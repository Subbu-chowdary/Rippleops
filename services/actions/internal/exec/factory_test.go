package exec

import "testing"

func TestFactoryDefaultTools(t *testing.T) {
	f := New(nil)
	if !f.Has(ToolProposeWO) || !f.Has(ToolConfirmWO) {
		t.Fatal(f.List())
	}
	f.Record("propose", "org", "p1", ToolProposeWO, nil) // nil Trace ok
}
