package graph

// DemoPlantBatch returns the demo plant: enough machines, tickets, parts, people and documents that a new user can
// explore it, ask varied questions and see real lists, while staying small enough to read in one sitting.
// Ids of the original Line 3 compressor story are kept, because other code and tests refer to them.
func DemoPlantBatch() IngestBatch {
	n := func(id, label string, props map[string]any) Node {
		return Node{ID: id, Labels: []string{label}, Properties: props}
	}
	var edges []Edge
	link := func(from, typ, to string, props ...map[string]any) {
		e := Edge{ID: "e-" + from + "-" + typ + "-" + to, Type: typ, From: from, To: to}
		if len(props) > 0 {
			e.Properties = props[0]
		}
		edges = append(edges, e)
	}

	entities := []Node{
		n("plant-1", "Plant", map[string]any{"name": "Hyderabad Plant A"}),
		n("line-1", "Line", map[string]any{"name": "Line 1", "code": "L1", "area": "Packaging"}),
		n("line-2", "Line", map[string]any{"name": "Line 2", "code": "L2", "area": "Utilities"}),
		n("line-3", "Line", map[string]any{"name": "Line 3", "code": "L3", "area": "Compressed air"}),

		n("machine-l3-comp", "Machine", map[string]any{"code": "LINE3-COMP", "name": "Line 3 Compressor", "type": "screw_compressor", "status": "running"}),
		n("machine-l1-conv", "Machine", map[string]any{"code": "LINE1-CONV", "name": "Line 1 Conveyor", "type": "belt_conveyor", "status": "running"}),
		n("machine-pump-7", "Machine", map[string]any{"code": "PUMP-7", "name": "Cooling water pump 7", "type": "centrifugal_pump", "status": "under_watch"}),
		n("machine-boiler-2", "Machine", map[string]any{"code": "BOILER-2", "name": "Steam boiler 2", "type": "fire_tube_boiler", "status": "running"}),
		n("machine-chiller-2", "Machine", map[string]any{"code": "LINE2-CHILLER", "name": "Line 2 Chiller", "type": "water_chiller", "status": "running"}),

		n("comp-discharge-valve", "Component", map[string]any{"name": "Discharge valve", "code": "DV-01"}),
		n("comp-pump7-bearing", "Component", map[string]any{"name": "Drive-end bearing", "code": "P7-DE"}),
		n("comp-conv-belt", "Component", map[string]any{"name": "Drive belt", "code": "L1-BELT"}),
		n("comp-boiler-burner", "Component", map[string]any{"name": "Burner nozzle", "code": "B2-BRN"}),

		n("fault-pressure-drop", "Fault", map[string]any{"name": "pressure drop", "code": "F-PRESS-DROP"}),
		n("fault-bearing-noise", "Fault", map[string]any{"name": "bearing noise", "code": "F-BRG-NOISE"}),
		n("fault-belt-slip", "Fault", map[string]any{"name": "belt slipping", "code": "F-BELT-SLIP"}),
		n("fault-low-steam", "Fault", map[string]any{"name": "low steam pressure", "code": "F-LOW-STEAM"}),
		n("fault-oil-leak", "Fault", map[string]any{"name": "oil leak", "code": "F-OIL-LEAK"}),
		n("fault-seal-leak", "Fault", map[string]any{"name": "seal leak", "code": "F-SEAL-LEAK"}),
		n("fault-overheat", "Fault", map[string]any{"name": "motor overheating", "code": "F-OVERHEAT"}),

		n("MT-1042", "Ticket", map[string]any{"id": "MT-1042", "summary": "Line 3 compressor pressure drop", "resolved": true, "opened": "2026-11-12"}),
		n("MT-1051", "Ticket", map[string]any{"id": "MT-1051", "summary": "Pump 7 bearing noise", "resolved": true, "opened": "2026-11-15"}),
		n("MT-1063", "Ticket", map[string]any{"id": "MT-1063", "summary": "Line 1 conveyor belt slipping", "resolved": true, "opened": "2026-11-18"}),
		n("MT-1077", "Ticket", map[string]any{"id": "MT-1077", "summary": "Boiler 2 low steam pressure", "resolved": true, "opened": "2026-11-21"}),
		n("MT-1080", "Ticket", map[string]any{"id": "MT-1080", "summary": "Line 3 compressor oil leak at the cooler", "resolved": true, "opened": "2026-11-24"}),
		n("MT-1088", "Ticket", map[string]any{"id": "MT-1088", "summary": "Pump 7 mechanical seal leak", "resolved": false, "opened": "2026-11-28"}),
		n("MT-1091", "Ticket", map[string]any{"id": "MT-1091", "summary": "Line 1 conveyor motor overheating", "resolved": false, "opened": "2026-12-01"}),
		n("MT-1095", "Ticket", map[string]any{"id": "MT-1095", "summary": "Line 2 chiller low cooling", "resolved": false, "opened": "2026-12-03"}),

		n("fix-seal-replace", "Fix", map[string]any{"description": "Replaced discharge valve seal", "sop_step": 4}),
		n("fix-bearing-replace", "Fix", map[string]any{"description": "Replaced drive-end bearing and re-greased", "sop_step": 3}),
		n("fix-belt-tension", "Fix", map[string]any{"description": "Replaced worn drive belt and set tension", "sop_step": 2}),
		n("fix-burner-clean", "Fix", map[string]any{"description": "Cleaned and replaced the burner nozzle", "sop_step": 5}),
		n("fix-oring-replace", "Fix", map[string]any{"description": "Replaced the oil cooler O-ring", "sop_step": 6}),

		n("step-sop-4", "Step", map[string]any{"name": "Isolate and replace seal", "order": 4}),
		n("step-pump-3", "Step", map[string]any{"name": "Replace the drive-end bearing", "order": 3}),
		n("step-belt-2", "Step", map[string]any{"name": "Replace and tension the belt", "order": 2}),
		n("step-boiler-5", "Step", map[string]any{"name": "Clean the burner nozzle", "order": 5}),
		n("step-sop-6", "Step", map[string]any{"name": "Replace the oil cooler O-ring", "order": 6}),

		n("part-seal-dv", "Part", map[string]any{"code": "SEAL-DV-22", "name": "Discharge valve seal"}),
		n("part-seal-dv18", "Part", map[string]any{"code": "SEAL-DV-18", "name": "Inlet valve seal"}),
		n("part-brg-6205", "Part", map[string]any{"code": "BRG-6205", "name": "Deep groove ball bearing 6205"}),
		n("part-belt-v42", "Part", map[string]any{"code": "BELT-V-42", "name": "V-belt 42 inch"}),
		n("part-oring-24", "Part", map[string]any{"code": "ORING-24", "name": "O-ring 24 mm, oil cooler"}),
		n("part-seal-ms35", "Part", map[string]any{"code": "SEAL-MS-35", "name": "Mechanical seal 35 mm"}),
		n("part-filter-a1", "Part", map[string]any{"code": "FILTER-A1", "name": "Air filter cartridge"}),
		n("part-nozzle-bn3", "Part", map[string]any{"code": "NOZZLE-BN-3", "name": "Burner nozzle size 3"}),

		n("bin-b14", "Bin", map[string]any{"code": "B-14", "location": "Stores aisle 2"}),
		n("bin-b12", "Bin", map[string]any{"code": "B-12", "location": "Stores aisle 2"}),
		n("bin-b03", "Bin", map[string]any{"code": "B-03", "location": "Stores aisle 1"}),
		n("bin-b07", "Bin", map[string]any{"code": "B-07", "location": "Stores aisle 1"}),
		n("bin-b15", "Bin", map[string]any{"code": "B-15", "location": "Stores aisle 3"}),
		n("bin-b02", "Bin", map[string]any{"code": "B-02", "location": "Stores aisle 1"}),
		n("bin-b09", "Bin", map[string]any{"code": "B-09", "location": "Stores aisle 3"}),

		n("person-ravi", "Person", map[string]any{"name": "Ravi", "role": "technician"}),
		n("person-suresh", "Person", map[string]any{"name": "Suresh", "role": "supervisor"}),
		n("person-meena", "Person", map[string]any{"name": "Meena", "role": "technician"}),
		n("person-arjun", "Person", map[string]any{"name": "Arjun", "role": "boiler operator"}),
		n("person-priya", "Person", map[string]any{"name": "Priya", "role": "maintenance planner"}),
		n("person-kiran", "Person", map[string]any{"name": "Kiran", "role": "stores keeper"}),
	}
	docs := []Node{
		n("doc-sop-comp", "Document", map[string]any{"title": "Compressor Maintenance SOP", "language": "en"}),
		n("doc-ticket-log", "Document", map[string]any{"title": "CMMS ticket export", "language": "en"}),
		n("doc-sop-pump", "Document", map[string]any{"title": "Pump Bearing Replacement SOP", "language": "en"}),
		n("doc-sop-conveyor", "Document", map[string]any{"title": "Conveyor Belt Tensioning SOP", "language": "en"}),
		n("doc-boiler-manual", "Document", map[string]any{"title": "Boiler 2 Operating Manual", "language": "en"}),
		n("doc-stores", "Document", map[string]any{"title": "Stores stock list", "language": "en"}),
	}

	// Plant structure and owners.
	for _, l := range []string{"line-1", "line-2", "line-3"} {
		link(l, "PART_OF", "plant-1")
	}
	link("machine-l3-comp", "ON_LINE", "line-3")
	link("machine-l1-conv", "ON_LINE", "line-1")
	link("machine-pump-7", "ON_LINE", "line-2")
	link("machine-boiler-2", "ON_LINE", "line-2")
	link("machine-chiller-2", "ON_LINE", "line-2")
	link("machine-l3-comp", "OWNED_BY", "person-suresh")
	link("machine-l1-conv", "OWNED_BY", "person-priya")
	link("machine-pump-7", "OWNED_BY", "person-meena")
	link("machine-boiler-2", "OWNED_BY", "person-arjun")
	link("machine-chiller-2", "OWNED_BY", "person-priya")
	link("comp-discharge-valve", "PART_OF", "machine-l3-comp")
	link("comp-pump7-bearing", "PART_OF", "machine-pump-7")
	link("comp-conv-belt", "PART_OF", "machine-l1-conv")
	link("comp-boiler-burner", "PART_OF", "machine-boiler-2")

	// Tickets: machine, fault, fix, who handled it.
	ticket := func(id, machine, fault, fix, person string) {
		link(id, "REPORTED_ON", machine)
		link(id, "OF_TYPE", fault)
		if fix != "" {
			link(id, "RESOLVED_BY", fix)
		}
		link(id, "HANDLED_BY", person)
	}
	ticket("MT-1042", "machine-l3-comp", "fault-pressure-drop", "fix-seal-replace", "person-ravi")
	ticket("MT-1051", "machine-pump-7", "fault-bearing-noise", "fix-bearing-replace", "person-meena")
	ticket("MT-1063", "machine-l1-conv", "fault-belt-slip", "fix-belt-tension", "person-ravi")
	ticket("MT-1077", "machine-boiler-2", "fault-low-steam", "fix-burner-clean", "person-arjun")
	ticket("MT-1080", "machine-l3-comp", "fault-oil-leak", "fix-oring-replace", "person-ravi")
	ticket("MT-1088", "machine-pump-7", "fault-seal-leak", "", "person-meena")
	ticket("MT-1091", "machine-l1-conv", "fault-overheat", "", "person-priya")
	ticket("MT-1095", "machine-chiller-2", "fault-pressure-drop", "", "person-priya")

	// Fixes: the part they used and the SOP step they followed.
	link("fix-seal-replace", "USES_PART", "part-seal-dv")
	link("fix-seal-replace", "FOLLOWS", "step-sop-4")
	link("fix-bearing-replace", "USES_PART", "part-brg-6205")
	link("fix-bearing-replace", "FOLLOWS", "step-pump-3")
	link("fix-belt-tension", "USES_PART", "part-belt-v42")
	link("fix-belt-tension", "FOLLOWS", "step-belt-2")
	link("fix-burner-clean", "USES_PART", "part-nozzle-bn3")
	link("fix-burner-clean", "FOLLOWS", "step-boiler-5")
	link("fix-oring-replace", "USES_PART", "part-oring-24")
	link("fix-oring-replace", "FOLLOWS", "step-sop-6")

	// Stock: what the stock check answers. SEAL-MS-35 is out of stock on purpose.
	stock := map[string][2]any{
		"part-seal-dv": {"bin-b14", 3}, "part-seal-dv18": {"bin-b12", 1}, "part-brg-6205": {"bin-b03", 6},
		"part-belt-v42": {"bin-b07", 2}, "part-oring-24": {"bin-b14", 12}, "part-seal-ms35": {"bin-b15", 0},
		"part-filter-a1": {"bin-b02", 8}, "part-nozzle-bn3": {"bin-b09", 4},
	}
	for _, p := range []string{"part-seal-dv", "part-seal-dv18", "part-brg-6205", "part-belt-v42", "part-oring-24", "part-seal-ms35", "part-filter-a1", "part-nozzle-bn3"} {
		link(p, "STOCKED_IN", stock[p][0].(string), map[string]any{"qty": stock[p][1]})
	}
	link("bin-b14", "KEPT_BY", "person-kiran")

	chunk := func(id, doc string, page int, text string, mentions ...string) ChunkEvidence {
		return ChunkEvidence{ID: id, DocID: doc, Language: "en", Page: page, Text: text, Mentions: mentions, Embedding: demoEmbed(text)}
	}
	chunks := []ChunkEvidence{
		chunk("chunk-sop-4", "doc-sop-comp", 4, "SOP Step 4: For compressor pressure drop, isolate the discharge line, remove the discharge valve seal, and replace with part SEAL-DV-22. Torque to spec and verify pressure recovery.", "machine-l3-comp", "fault-pressure-drop", "part-seal-dv"),
		chunk("chunk-sop-6", "doc-sop-comp", 6, "SOP Step 6: For an oil leak at the compressor oil cooler, drain the cooler, replace O-ring ORING-24, refill with the specified oil and run for ten minutes checking for drips.", "machine-l3-comp", "fault-oil-leak", "part-oring-24"),
		chunk("chunk-ticket-1042", "doc-ticket-log", 1, "Ticket MT-1042: Line 3 compressor pressure drop. Resolved by replacing discharge valve seal. Part SEAL-DV-22 used. Handled by Ravi.", "machine-l3-comp", "fault-pressure-drop", "MT-1042", "part-seal-dv"),
		chunk("chunk-ticket-1051", "doc-ticket-log", 1, "Ticket MT-1051: Pump 7 bearing noise on the drive end. Resolved by replacing bearing BRG-6205 and re-greasing. Handled by Meena.", "machine-pump-7", "fault-bearing-noise", "MT-1051", "part-brg-6205"),
		chunk("chunk-ticket-1063", "doc-ticket-log", 2, "Ticket MT-1063: Line 1 conveyor belt slipping under load. Resolved by replacing the worn V-belt BELT-V-42 and setting tension. Handled by Ravi.", "machine-l1-conv", "fault-belt-slip", "MT-1063", "part-belt-v42"),
		chunk("chunk-ticket-1077", "doc-ticket-log", 2, "Ticket MT-1077: Boiler 2 low steam pressure. Resolved by cleaning the burner and fitting a new nozzle NOZZLE-BN-3. Handled by Arjun.", "machine-boiler-2", "fault-low-steam", "MT-1077", "part-nozzle-bn3"),
		chunk("chunk-ticket-1080", "doc-ticket-log", 3, "Ticket MT-1080: Line 3 compressor oil leak at the cooler. Resolved by replacing O-ring ORING-24 per SOP step 6. Handled by Ravi.", "machine-l3-comp", "fault-oil-leak", "MT-1080", "part-oring-24"),
		chunk("chunk-ticket-1088", "doc-ticket-log", 3, "Ticket MT-1088 (open): Pump 7 mechanical seal leaking. Needs mechanical seal SEAL-MS-35, which is out of stock. Assigned to Meena.", "machine-pump-7", "fault-seal-leak", "MT-1088", "part-seal-ms35"),
		chunk("chunk-ticket-1091", "doc-ticket-log", 4, "Ticket MT-1091 (open): Line 1 conveyor motor overheating after long runs. Check the motor fan and ventilation. Planner: Priya.", "machine-l1-conv", "fault-overheat", "MT-1091"),
		chunk("chunk-ticket-1095", "doc-ticket-log", 4, "Ticket MT-1095 (open): Line 2 chiller low cooling, refrigerant pressure lower than normal. Planner: Priya.", "machine-chiller-2", "MT-1095"),
		chunk("chunk-pump-3", "doc-sop-pump", 3, "Pump bearing SOP step 3: lock out the pump, remove the coupling guard, pull the drive-end bearing and fit a new BRG-6205. Re-grease with 15 g and check vibration after start-up.", "machine-pump-7", "fault-bearing-noise", "part-brg-6205"),
		chunk("chunk-belt-2", "doc-sop-conveyor", 2, "Conveyor SOP step 2: stop and lock out Line 1, release the take-up, fit belt BELT-V-42 and tension until a 10 kg load deflects it 15 mm at mid-span.", "machine-l1-conv", "fault-belt-slip", "part-belt-v42"),
		chunk("chunk-boiler-5", "doc-boiler-manual", 5, "Boiler 2 manual section 5: if steam pressure is low, check fuel supply, then clean the burner and replace a worn nozzle with NOZZLE-BN-3. Only a certified boiler operator may do this.", "machine-boiler-2", "fault-low-steam", "part-nozzle-bn3"),
		chunk("chunk-inventory", "doc-ticket-log", 2, "Spare SEAL-DV-22 stocked in bin B-14. Current quantity 3.", "part-seal-dv", "bin-b14"),
		chunk("chunk-stores-1", "doc-stores", 1, "Stores stock list, aisle 1: BRG-6205 bearings 6 in bin B-03; BELT-V-42 belts 2 in bin B-07; FILTER-A1 air filters 8 in bin B-02.", "part-brg-6205", "part-belt-v42", "part-filter-a1"),
		chunk("chunk-stores-2", "doc-stores", 2, "Stores stock list, aisles 2 and 3: SEAL-DV-22 seals 3 and ORING-24 O-rings 12 in bin B-14; SEAL-DV-18 seal 1 in bin B-12; SEAL-MS-35 mechanical seal 0 in bin B-15 (reorder raised); NOZZLE-BN-3 nozzles 4 in bin B-09. Stores keeper: Kiran.", "part-seal-dv", "part-oring-24", "part-seal-dv18", "part-seal-ms35", "part-nozzle-bn3"),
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
