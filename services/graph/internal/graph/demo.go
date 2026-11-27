package graph

// DemoPlantBatch returns a small plant-maintenance knowledge graph for local demos.
func DemoPlantBatch() IngestBatch {
	plant := Node{ID: "plant-1", Labels: []string{"Plant"}, Properties: map[string]any{"name": "Hyderabad Plant A"}}
	line3 := Node{ID: "line-3", Labels: []string{"Line"}, Properties: map[string]any{"name": "Line 3", "code": "L3"}}
	machine := Node{ID: "machine-l3-comp", Labels: []string{"Machine"}, Properties: map[string]any{
		"code": "LINE3-COMP", "name": "Line 3 Compressor", "type": "screw_compressor",
	}}
	comp := Node{ID: "comp-discharge-valve", Labels: []string{"Component"}, Properties: map[string]any{
		"name": "Discharge valve", "code": "DV-01",
	}}
	fault := Node{ID: "fault-pressure-drop", Labels: []string{"Fault"}, Properties: map[string]any{
		"name": "pressure drop", "code": "F-PRESS-DROP",
	}}
	ticket := Node{ID: "ticket-MT-1042", Labels: []string{"Ticket"}, Properties: map[string]any{
		"id": "MT-1042", "summary": "Line 3 compressor pressure drop", "resolved": true,
	}}
	fix := Node{ID: "fix-seal-replace", Labels: []string{"Fix"}, Properties: map[string]any{
		"description": "Replaced discharge valve seal", "sop_step": 4,
	}}
	step := Node{ID: "step-sop-4", Labels: []string{"Step"}, Properties: map[string]any{
		"name": "Isolate and replace seal", "order": 4,
	}}
	part := Node{ID: "part-seal-dv", Labels: []string{"Part"}, Properties: map[string]any{
		"code": "SEAL-DV-22", "name": "Discharge valve seal",
	}}
	bin := Node{ID: "bin-b14", Labels: []string{"Bin"}, Properties: map[string]any{
		"code": "B-14", "location": "Stores aisle 2",
	}}
	ravi := Node{ID: "person-ravi", Labels: []string{"Person"}, Properties: map[string]any{
		"name": "Ravi", "role": "technician",
	}}
	owner := Node{ID: "person-suresh", Labels: []string{"Person"}, Properties: map[string]any{
		"name": "Suresh", "role": "supervisor",
	}}
	docSOP := Node{ID: "doc-sop-comp", Labels: []string{"Document"}, Properties: map[string]any{
		"title": "Compressor Maintenance SOP", "language": "en",
	}}
	docTicket := Node{ID: "doc-ticket-log", Labels: []string{"Document"}, Properties: map[string]any{
		"title": "CMMS ticket export", "language": "en",
	}}

	chunks := []ChunkEvidence{
		{
			ID: "chunk-sop-4", DocID: "doc-sop-comp", Language: "en", Page: 4,
			Text: "SOP Step 4: For compressor pressure drop, isolate the discharge line, remove the discharge valve seal, and replace with part SEAL-DV-22. Torque to spec and verify pressure recovery.",
			Mentions: []string{"machine-l3-comp", "fault-pressure-drop", "part-seal-dv"},
			Embedding: demoEmbed("sop pressure drop seal replace discharge valve"),
		},
		{
			ID: "chunk-ticket-1042", DocID: "doc-ticket-log", Language: "en", Page: 1,
			Text: "Ticket MT-1042: Line 3 compressor pressure drop. Resolved by replacing discharge valve seal. Part SEAL-DV-22 used. Handled by Ravi.",
			Mentions: []string{"machine-l3-comp", "fault-pressure-drop", "ticket-MT-1042", "part-seal-dv"},
			Embedding: demoEmbed("ticket MT-1042 pressure drop seal replaced"),
		},
		{
			ID: "chunk-inventory", DocID: "doc-ticket-log", Language: "en", Page: 2,
			Text: "Spare SEAL-DV-22 stocked in bin B-14. Current quantity 3.",
			Mentions: []string{"part-seal-dv", "bin-b14"},
			Embedding: demoEmbed("seal stock bin inventory SEAL-DV-22"),
		},
	}

	entities := []Node{plant, line3, machine, comp, fault, ticket, fix, step, part, bin, ravi, owner}
	docs := []Node{docSOP, docTicket}
	edges := []Edge{
		{ID: "e-l3-plant", Type: "PART_OF", From: "line-3", To: "plant-1"},
		{ID: "e-m-line", Type: "ON_LINE", From: "machine-l3-comp", To: "line-3"},
		{ID: "e-c-m", Type: "PART_OF", From: "comp-discharge-valve", To: "machine-l3-comp"},
		{ID: "e-t-m", Type: "REPORTED_ON", From: "ticket-MT-1042", To: "machine-l3-comp"},
		{ID: "e-t-f", Type: "OF_TYPE", From: "ticket-MT-1042", To: "fault-pressure-drop"},
		{ID: "e-t-fix", Type: "RESOLVED_BY", From: "ticket-MT-1042", To: "fix-seal-replace"},
		{ID: "e-fix-part", Type: "USES_PART", From: "fix-seal-replace", To: "part-seal-dv"},
		{ID: "e-fix-step", Type: "FOLLOWS", From: "fix-seal-replace", To: "step-sop-4"},
		{ID: "e-part-bin", Type: "STOCKED_IN", From: "part-seal-dv", To: "bin-b14", Properties: map[string]any{"qty": 3}},
		{ID: "e-m-owner", Type: "OWNED_BY", From: "machine-l3-comp", To: "person-suresh"},
		{ID: "e-t-person", Type: "HANDLED_BY", From: "ticket-MT-1042", To: "person-ravi"},
	}

	return IngestBatch{Documents: docs, Entities: entities, Chunks: chunks, Edges: edges}
}

// demoEmbedDims must match RIPPLEOPS_EMBEDDING_DIMS / Relate vector index (default 768).
const demoEmbedDims = 768

// demoEmbed is a deterministic pseudo-embedding for offline hybrid demos.
func demoEmbed(s string) []float32 {
	v := make([]float32, demoEmbedDims)
	for i, r := range s {
		v[i%demoEmbedDims] += float32(int(r)%7) / 7
	}
	n := float32(0)
	for _, x := range v {
		n += x * x
	}
	inv := float32(1)
	if n > 0 {
		inv = 1 / float32(sqrt32(n))
	}
	for i := range v {
		v[i] *= inv
	}
	return v
}

func sqrt32(x float32) float32 {
	// Newton
	z := x
	if z == 0 {
		return 0
	}
	for i := 0; i < 8; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
