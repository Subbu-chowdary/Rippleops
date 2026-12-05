package graph

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// MemoryStore is an in-process graph used for local development when Relate FFI
// is unavailable. Production deployments should use the Relate backend.
type MemoryStore struct {
	mu       sync.RWMutex
	path     string
	nodes    map[string]Node
	edges    []Edge
	chunks   map[string]ChunkEvidence
	woSeq    int
	capacity *CapacityGate
	counter  *Counter
}

func NewMemoryStore(path string) *MemoryStore {
	g := CapacityFromEnv()
	return &MemoryStore{
		path:     path,
		nodes:    map[string]Node{},
		chunks:   map[string]ChunkEvidence{},
		capacity: &g,
		counter:  &Counter{},
	}
}

func (s *MemoryStore) Backend() string { return "memory" }
func (s *MemoryStore) Path() string    { return s.path }

func (s *MemoryStore) Close(ctx context.Context) error { return nil }

func (s *MemoryStore) Schema(ctx context.Context) (SchemaSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	nc := map[string]int{}
	for _, n := range s.nodes {
		for _, l := range n.Labels {
			nc[l]++
		}
	}
	ec := map[string]int{}
	for _, e := range s.edges {
		ec[e.Type]++
	}
	return SchemaSummary{
		Backend:    s.Backend(),
		StorePath:  s.path,
		NodeCounts: nc,
		EdgeCounts: ec,
		ChunkCount: len(s.chunks),
	}, nil
}

func (s *MemoryStore) UpsertBatch(ctx context.Context, batch IngestBatch) error {
	_, span := otel.Tracer("rippleops/graph").Start(ctx, "memory.UpsertBatch")
	defer span.End()
	if err := s.capacity.Admit(s.counter, batch); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range batch.Documents {
		s.nodes[n.ID] = n
	}
	for _, n := range batch.DocumentVersions {
		s.nodes[n.ID] = n
	}
	for _, n := range batch.Entities {
		s.nodes[n.ID] = n
	}
	for _, n := range batch.Claims {
		s.nodes[n.ID] = n
	}
	for _, c := range batch.Chunks {
		s.chunks[c.ID] = c
		s.nodes[c.ID] = Node{
			ID:     c.ID,
			Labels: []string{"Chunk"},
			Properties: map[string]any{
				"text": c.Text, "language": c.Language, "page": c.Page, "doc_id": c.DocID,
				"doc_version": c.DocVersion, "principals": c.Principals,
				"permission_policy_id": c.PermissionPolicyID,
			},
		}
		if c.DocID != "" {
			s.edges = append(s.edges, Edge{ID: "e-" + c.ID + "-from", Type: "FROM", From: c.ID, To: c.DocID})
		}
		for _, m := range c.Mentions {
			s.edges = append(s.edges, Edge{ID: "e-" + c.ID + "-m-" + m, Type: "MENTIONS", From: c.ID, To: m})
		}
	}
	s.edges = append(s.edges, batch.Edges...)
	s.counter.AddBatch(batch)
	span.SetAttributes(attribute.Int("batch.entities", len(batch.Entities)), attribute.Int("batch.chunks", len(batch.Chunks)))
	return nil
}

// ListContradictions returns dual-live claim conflict groups (P8).
// By default only unresolved CONTRADICTS edges are returned; pass includeResolved=true for all.
func (s *MemoryStore) ListContradictions(ctx context.Context, subject string) ([]map[string]any, error) {
	return s.ListContradictionsFilter(ctx, subject, false)
}

func (s *MemoryStore) ListContradictionsFilter(ctx context.Context, subject string, includeResolved bool) ([]map[string]any, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	claims := map[string]Node{}
	for id, n := range s.nodes {
		for _, l := range n.Labels {
			if l == "Claim" {
				claims[id] = n
				break
			}
		}
	}
	subject = strings.ToLower(strings.TrimSpace(subject))
	type pair struct{ a, b string }
	seen := map[pair]bool{}
	var out []map[string]any
	for _, e := range s.edges {
		if e.Type != "CONTRADICTS" {
			continue
		}
		status, _ := e.Properties["status"].(string)
		if status == "" {
			status = "unresolved"
		}
		if !includeResolved && status != "unresolved" {
			continue
		}
		a, b := e.From, e.To
		if a > b {
			a, b = b, a
		}
		if seen[pair{a, b}] {
			continue
		}
		seen[pair{a, b}] = true
		ca, oka := claims[a]
		cb, okb := claims[b]
		if !oka || !okb {
			continue
		}
		sa, _ := ca.Properties["subject"].(string)
		if subject != "" && !strings.EqualFold(sa, subject) {
			continue
		}
		row := map[string]any{
			"conflict_id": "conflict:" + a + ":" + b,
			"status":      status,
			"subject":     ca.Properties["subject"],
			"predicate":   ca.Properties["predicate"],
			"values":      []any{ca.Properties["object"], cb.Properties["object"]},
			"claims":      []Node{s.claimView(ca), s.claimView(cb)},
		}
		// What was decided, when and by whom, once someone has decided.
		for _, k := range []string{"resolution", "resolved_at", "resolved_by", "resolution_note"} {
			if v, ok := e.Properties[k]; ok && v != "" {
				row[k] = v
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// claimView is a claim as the console reads it: its own properties plus the title of the document it came from.
// The caller holds the lock.
func (s *MemoryStore) claimView(n Node) Node {
	props := make(map[string]any, len(n.Properties)+1)
	for k, v := range n.Properties {
		props[k] = v
	}
	if doc, ok := s.nodes[str(n.Properties["doc_id"])]; ok {
		if t := str(doc.Properties["title"]); t != "" {
			props["doc_title"] = t
		}
	}
	n.Properties = props
	return n
}

// ResolveContradiction marks CONTRADICTS edges resolved and optionally adds SUPERSEDES. by is who decided.
// resolution: prefer_a | prefer_b | scope_both | escalate
func (s *MemoryStore) ResolveContradiction(ctx context.Context, conflictID, resolution, note, by string) (map[string]any, error) {
	parts := strings.Split(conflictID, ":")
	if len(parts) != 3 || parts[0] != "conflict" {
		return nil, fmt.Errorf("invalid conflict_id")
	}
	a, b := parts[1], parts[2]
	// The same four decisions as the Relate store; anything else is refused, never quietly read as scope_both.
	switch resolution {
	case "prefer_a", "prefer_b", "scope_both", "escalate":
	default:
		return nil, fmt.Errorf("unknown resolution %q", resolution)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ca, oka := s.nodes[a]
	cb, okb := s.nodes[b]
	if !oka || !okb {
		return nil, fmt.Errorf("claims not found")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i := range s.edges {
		e := &s.edges[i]
		if e.Type != "CONTRADICTS" {
			continue
		}
		if (e.From == a && e.To == b) || (e.From == b && e.To == a) {
			if e.Properties == nil {
				e.Properties = map[string]any{}
			}
			// escalate hands the decision to an owner: the conflict stays unresolved so confirmation stays blocked.
			if resolution == "escalate" {
				e.Properties["status"] = "unresolved"
			} else {
				e.Properties["status"] = "resolved"
			}
			e.Properties["resolution"] = resolution
			e.Properties["resolved_at"] = now
			if by != "" {
				e.Properties["resolved_by"] = by
			}
			if note != "" {
				e.Properties["resolution_note"] = note
			}
		}
	}
	switch resolution {
	case "prefer_a":
		if ca.Properties == nil {
			ca.Properties = map[string]any{}
		}
		if cb.Properties == nil {
			cb.Properties = map[string]any{}
		}
		ca.Properties["verification_state"] = "human_verified"
		cb.Properties["verification_state"] = "superseded"
		s.nodes[a], s.nodes[b] = ca, cb
		s.edges = append(s.edges, Edge{
			ID: "e-supersedes-" + a + "-" + b, Type: "SUPERSEDES", From: a, To: b,
			Properties: map[string]any{"resolved_at": now},
		})
	case "prefer_b":
		if ca.Properties == nil {
			ca.Properties = map[string]any{}
		}
		if cb.Properties == nil {
			cb.Properties = map[string]any{}
		}
		cb.Properties["verification_state"] = "human_verified"
		ca.Properties["verification_state"] = "superseded"
		s.nodes[a], s.nodes[b] = ca, cb
		s.edges = append(s.edges, Edge{
			ID: "e-supersedes-" + b + "-" + a, Type: "SUPERSEDES", From: b, To: a,
			Properties: map[string]any{"resolved_at": now},
		})
	case "escalate":
		if ca.Properties == nil {
			ca.Properties = map[string]any{}
		}
		if cb.Properties == nil {
			cb.Properties = map[string]any{}
		}
		ca.Properties["verification_state"] = "escalated"
		cb.Properties["verification_state"] = "escalated"
		s.nodes[a], s.nodes[b] = ca, cb
	default: // scope_both — keep dual-live but mark reviewed
		if ca.Properties == nil {
			ca.Properties = map[string]any{}
		}
		if cb.Properties == nil {
			cb.Properties = map[string]any{}
		}
		ca.Properties["verification_state"] = "human_reviewed"
		cb.Properties["verification_state"] = "human_reviewed"
		s.nodes[a], s.nodes[b] = ca, cb
	}
	outStatus := "resolved"
	if resolution == "escalate" {
		outStatus = "unresolved"
	}
	return map[string]any{
		"conflict_id": conflictID, "resolution": resolution, "status": outStatus, "resolved_at": now, "resolved_by": by,
	}, nil
}

func (s *MemoryStore) SeedDemo(ctx context.Context) error {
	batch := DemoPlantBatch()
	return s.UpsertBatch(ctx, batch)
}

func (s *MemoryStore) HybridSearch(ctx context.Context, query string, embedding []float32, topK int) (EvidenceBundle, error) {
	return s.HybridSearchACL(ctx, query, embedding, topK, nil)
}

// HybridSearchACL applies principal filtering before ranking (P4 / S11).
func (s *MemoryStore) HybridSearchACL(ctx context.Context, query string, embedding []float32, topK int, principals []string) (EvidenceBundle, error) {
	start := time.Now()
	_, span := otel.Tracer("rippleops/graph").Start(ctx, "memory.HybridSearch")
	defer span.End()
	if topK <= 0 {
		topK = 5
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	type scored struct {
		c     ChunkEvidence
		score float64
	}
	var hits []scored
	q := strings.ToLower(query)
	for _, c := range s.chunks {
		if principals != nil && !PrincipalAllowed(c.Principals, principals) {
			continue
		}
		score := keywordScore(q, c.Text)
		if len(embedding) > 0 && len(c.Embedding) > 0 {
			score = 0.35*score + 0.65*cosine(embedding, c.Embedding)
		}
		if score > 0 {
			hits = append(hits, scored{c: c, score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > topK {
		hits = hits[:topK]
	}

	bundle := EvidenceBundle{Query: query, LatencyMS: time.Since(start).Milliseconds()}
	seenTicket := map[string]bool{}
	pathSet := map[string]bool{}

	for _, h := range hits {
		bundle.Chunks = append(bundle.Chunks, h.c)
		for _, mid := range h.c.Mentions {
			pathSet[mid] = true
			// Expand machine → ticket → fix → part → bin → owner
			for _, e := range s.edges {
				if e.Type == "REPORTED_ON" && e.To == mid {
					seenTicket[e.From] = true
					pathSet[e.From] = true
				}
				if e.Type == "OWNED_BY" && e.From == mid {
					if n, ok := s.nodes[e.To]; ok {
						if name, _ := n.Properties["name"].(string); name != "" {
							bundle.Owners = append(bundle.Owners, name)
						}
					}
					pathSet[e.To] = true
				}
			}
		}
	}
	for tid := range seenTicket {
		bundle.TicketIDs = append(bundle.TicketIDs, tid)
		for _, e := range s.edges {
			if e.From == tid && e.Type == "RESOLVED_BY" {
				pathSet[e.To] = true
				for _, e2 := range s.edges {
					if e2.From == e.To && e2.Type == "USES_PART" {
						pathSet[e2.To] = true
						if n, ok := s.nodes[e2.To]; ok {
							if code, _ := n.Properties["code"].(string); code != "" {
								bundle.PartCodes = append(bundle.PartCodes, code)
								if stock, err := s.checkInventoryLocked(code); err == nil {
									bundle.Stock = append(bundle.Stock, stock)
									pathSet[stock.Bin] = true
								}
							}
						}
					}
				}
			}
		}
	}
	for id := range pathSet {
		if n, ok := s.nodes[id]; ok {
			label := id
			if len(n.Labels) > 0 {
				if code, ok := n.Properties["code"].(string); ok && code != "" {
					label = n.Labels[0] + ":" + code
				} else if name, ok := n.Properties["name"].(string); ok && name != "" {
					label = n.Labels[0] + ":" + name
				} else {
					label = n.Labels[0] + ":" + id
				}
			}
			bundle.GraphPath = append(bundle.GraphPath, label)
		}
	}
	sort.Strings(bundle.GraphPath)
	bundle.LatencyMS = time.Since(start).Milliseconds()
	return bundle, nil
}

func (s *MemoryStore) CheckInventory(ctx context.Context, partCode string) (StockHit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.checkInventoryLocked(partCode)
}

func (s *MemoryStore) checkInventoryLocked(partCode string) (StockHit, error) {
	for _, n := range s.nodes {
		if !hasLabel(n, "Part") {
			continue
		}
		code, _ := n.Properties["code"].(string)
		if code != partCode {
			continue
		}
		for _, e := range s.edges {
			if e.From == n.ID && e.Type == "STOCKED_IN" {
				qty := 0
				switch v := e.Properties["qty"].(type) {
				case int:
					qty = v
				case float64:
					qty = int(v)
				}
				bin := e.To
				if bn, ok := s.nodes[e.To]; ok {
					if c, ok := bn.Properties["code"].(string); ok {
						bin = c
					}
				}
				return StockHit{PartCode: partCode, Qty: qty, Bin: bin}, nil
			}
		}
	}
	return StockHit{}, fmt.Errorf("part not found: %s", partCode)
}

func (s *MemoryStore) CreateWorkOrder(ctx context.Context, wo WorkOrder) (WorkOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.nodes {
		if hasLabel(n, "WorkOrder") {
			if k, _ := n.Properties["idempotency_key"].(string); k != "" && k == wo.IdempotencyKey {
				wo.ID, _ = n.Properties["id"].(string)
				return wo, nil
			}
		}
	}
	s.woSeq++
	if wo.ID == "" {
		wo.ID = fmt.Sprintf("WO-%d", 2290+s.woSeq)
	}
	id := "wo-" + wo.ID
	s.nodes[id] = Node{ID: id, Labels: []string{"WorkOrder"}, Properties: map[string]any{
		"id": wo.ID, "machine_code": wo.MachineCode, "assignee": wo.Assignee, "due": wo.Due,
		"description": wo.Description, "idempotency_key": wo.IdempotencyKey,
	}}
	ae := "ae-" + wo.ID
	s.nodes[ae] = Node{ID: ae, Labels: []string{"ActionEvent"}, Properties: map[string]any{
		"action": "create_work_order", "ref": wo.ID, "at": time.Now().UTC().Format(time.RFC3339),
	}}
	// link machine + person when present
	for _, n := range s.nodes {
		if hasLabel(n, "Machine") {
			if c, _ := n.Properties["code"].(string); c == wo.MachineCode {
				s.edges = append(s.edges, Edge{ID: "e-" + id + "-for", Type: "FOR", From: id, To: n.ID})
			}
		}
		if hasLabel(n, "Person") {
			if name, _ := n.Properties["name"].(string); strings.EqualFold(name, wo.Assignee) {
				s.edges = append(s.edges, Edge{ID: "e-" + id + "-asg", Type: "ASSIGNED_TO", From: id, To: n.ID})
			}
		}
	}
	return wo, nil
}

func (s *MemoryStore) CaptureFix(ctx context.Context, machineCode, faultName, description, technician string) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := fmt.Sprintf("fix-voice-%d", time.Now().UnixNano())
	n := Node{ID: id, Labels: []string{"Fix"}, Properties: map[string]any{
		"description": description, "source": "voice_capture", "technician": technician,
	}}
	s.nodes[id] = n
	for _, node := range s.nodes {
		if hasLabel(node, "Machine") {
			if c, _ := node.Properties["code"].(string); c == machineCode {
				s.edges = append(s.edges, Edge{ID: "e-" + id + "-m", Type: "APPLIED_ON", From: id, To: node.ID})
			}
		}
		if hasLabel(node, "Fault") {
			if name, _ := node.Properties["name"].(string); strings.EqualFold(name, faultName) {
				s.edges = append(s.edges, Edge{ID: "e-" + id + "-f", Type: "FOR_FAULT", From: id, To: node.ID})
			}
		}
	}
	return n, nil
}

func (s *MemoryStore) Lineage(ctx context.Context, seed, direction string, hops int) (LineageBundle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if hops <= 0 {
		hops = 2
	}
	if hops > 4 {
		hops = 4
	}
	dir := strings.ToLower(direction)
	if dir == "" {
		dir = "both"
	}
	bundle := LineageBundle{Seed: seed, Direction: dir, Hops: hops}

	resolve := func(key string) string {
		if _, ok := s.nodes[key]; ok {
			return key
		}
		for id, n := range s.nodes {
			if c, _ := n.Properties["code"].(string); c == key {
				return id
			}
			if name, _ := n.Properties["name"].(string); strings.EqualFold(name, key) {
				return id
			}
		}
		return key
	}
	start := resolve(seed)
	seenN := map[string]bool{}
	seenE := map[string]bool{}
	frontier := []string{start}
	for depth := 0; depth < hops; depth++ {
		next := []string{}
		for _, id := range frontier {
			n, ok := s.nodes[id]
			if !ok {
				continue
			}
			if !seenN[id] {
				seenN[id] = true
				bundle.Nodes = append(bundle.Nodes, n)
			}
			for _, e := range s.edges {
				if (dir == "down" || dir == "both") && e.From == id {
					ek := e.ID
					if ek == "" {
						ek = e.From + "-" + e.Type + "-" + e.To
					}
					if !seenE[ek] {
						seenE[ek] = true
						bundle.Edges = append(bundle.Edges, e)
					}
					if !seenN[e.To] {
						next = append(next, e.To)
					}
				}
				if (dir == "up" || dir == "both") && e.To == id {
					ek := e.ID
					if ek == "" {
						ek = e.From + "-" + e.Type + "-" + e.To
					}
					if !seenE[ek] {
						seenE[ek] = true
						bundle.Edges = append(bundle.Edges, e)
					}
					if !seenN[e.From] {
						next = append(next, e.From)
					}
				}
			}
		}
		frontier = next
		if len(frontier) == 0 {
			break
		}
	}
	for _, id := range frontier {
		if n, ok := s.nodes[id]; ok && !seenN[id] {
			seenN[id] = true
			bundle.Nodes = append(bundle.Nodes, n)
		}
	}
	// Unknown seed → empty bundle (no invented demo nodes).
	return bundle, nil
}

func hasLabel(n Node, label string) bool {
	for _, l := range n.Labels {
		if l == label {
			return true
		}
	}
	return false
}

func keywordScore(q, text string) float64 {
	if q == "" {
		return 0
	}
	t := strings.ToLower(text)
	score := 0.0
	for _, tok := range strings.Fields(q) {
		tok = strings.Trim(tok, ".,?!")
		if tok == "" {
			continue
		}
		if strings.Contains(t, tok) {
			score += 1
		}
		// demo bilingual tokens
		for _, syn := range bilingualSynonyms(tok) {
			if strings.Contains(t, syn) {
				score += 0.8
			}
		}
	}
	return score
}

func bilingualSynonyms(tok string) []string {
	m := map[string][]string{
		"pressure":   {"pressure", "drop", "pressure drop"},
		"drop":       {"pressure", "pressure drop"},
		"vastundi":   {"pressure", "drop", "pressure drop"},
		"dabav":      {"pressure", "drop"},
		"seal":       {"seal", "discharge", "gasket"},
		"seel":       {"seal", "discharge"},
		"stock":      {"seal", "inventory", "bin", "qty"},
		"unda":       {"seal", "stock", "inventory"},
		"hai":        {"stock", "inventory"},
		"compressor": {"compressor", "line 3", "line3"},
		"kompressor": {"compressor", "line 3"},
		"line":       {"line 3", "compressor", "line3"},
		"3":          {"line 3"},
		"last":       {"ticket", "resolved", "seal", "fix"},
		"chesaru":    {"replaced", "seal", "fix"},
		"kiya":       {"replaced", "fix"},
		"bearing":    {"bearing", "vibration"},
		"vibration":  {"bearing", "vibration", "alarm"},
		"leak":       {"leak", "seal", "valve"},
		"valve":      {"valve", "discharge", "seal"},
	}
	return m[strings.ToLower(tok)]
}

func cosine(a, b []float32) float64 {
	// Vectors from different models (or sizes) are not comparable; truncating one to the other gave false scores.
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	n := len(a)
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func isChunkNode(n Node) bool {
	for _, l := range n.Labels {
		if l == "Chunk" {
			return true
		}
	}
	return false
}

// Overview ranks entities by how many relationships they have, keeps the top `limit`, and returns the edges among them.
func (s *MemoryStore) Overview(ctx context.Context, limit int) (OverviewBundle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// Rank by the relationships the overview shows: a link to a hidden chunk does not make an entity central.
	degree := map[string]int{}
	for _, e := range s.edges {
		a, aok := s.nodes[e.From]
		b, bok := s.nodes[e.To]
		if aok && bok && !isChunkNode(a) && !isChunkNode(b) {
			degree[e.From]++
			degree[e.To]++
		}
	}
	var ents []Node
	for _, n := range s.nodes {
		if !isChunkNode(n) {
			ents = append(ents, n)
		}
	}
	sort.Slice(ents, func(i, j int) bool {
		if degree[ents[i].ID] != degree[ents[j].ID] {
			return degree[ents[i].ID] > degree[ents[j].ID]
		}
		return ents[i].ID < ents[j].ID
	})
	out := OverviewBundle{TotalNodes: len(ents)}
	for _, e := range s.edges { // entity relationships only, matching the nodes counted above
		a, aok := s.nodes[e.From]
		b, bok := s.nodes[e.To]
		if aok && bok && !isChunkNode(a) && !isChunkNode(b) {
			out.TotalEdges++
		}
	}
	keep := map[string]bool{}
	for i, n := range ents {
		if limit > 0 && i >= limit {
			break
		}
		keep[n.ID] = true
		out.Nodes = append(out.Nodes, n)
	}
	for _, e := range s.edges {
		if keep[e.From] && keep[e.To] {
			out.Edges = append(out.Edges, e)
		}
	}
	// Document -> entity links through the (hidden) chunks, as on the Relate store.
	docOf := map[string]string{}
	for _, e := range s.edges {
		if e.Type == "FROM" {
			docOf[e.From] = e.To
		}
	}
	seen := map[string]bool{}
	for _, e := range s.edges {
		if e.Type != "MENTIONS" {
			continue
		}
		d, ok := docOf[e.From]
		if !ok || !keep[d] || !keep[e.To] || seen[d+"|"+e.To] {
			continue
		}
		seen[d+"|"+e.To] = true
		out.Edges = append(out.Edges, Edge{ID: "d-" + d + "-" + e.To, Type: "MENTIONS", From: d, To: e.To})
	}
	return out, nil
}

func firstLabel(n Node) string {
	if len(n.Labels) == 0 {
		return "Entity"
	}
	return n.Labels[0]
}

// RelationshipSummary aggregates direct relationships and document-to-entity mentions by kind and type.
func (s *MemoryStore) RelationshipSummary(ctx context.Context) ([]RelationshipGroup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	counts := map[RelationshipGroup]int{}
	for _, e := range s.edges {
		a, aok := s.nodes[e.From]
		b, bok := s.nodes[e.To]
		if !aok || !bok || isChunkNode(a) || isChunkNode(b) {
			continue
		}
		counts[RelationshipGroup{SourceKind: firstLabel(a), Type: e.Type, TargetKind: firstLabel(b)}]++
	}
	docOf := map[string]string{}
	for _, e := range s.edges {
		if e.Type == "FROM" {
			docOf[e.From] = e.To
		}
	}
	seen := map[string]bool{}
	for _, e := range s.edges {
		if e.Type != "MENTIONS" {
			continue
		}
		d, dok := docOf[e.From]
		ent, eok := s.nodes[e.To]
		doc, docok := s.nodes[d]
		if !dok || !eok || !docok || isChunkNode(ent) || seen[d+"|"+e.To] {
			continue
		}
		seen[d+"|"+e.To] = true
		counts[RelationshipGroup{SourceKind: firstLabel(doc), Type: "MENTIONS", TargetKind: firstLabel(ent)}]++
	}
	return sortedGroups(counts), nil
}

func sortedGroups(m map[RelationshipGroup]int) []RelationshipGroup {
	out := make([]RelationshipGroup, 0, len(m))
	for g, c := range m {
		g.Count = c
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].SourceKind != out[j].SourceKind {
			return out[i].SourceKind < out[j].SourceKind
		}
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].TargetKind < out[j].TargetKind
	})
	return out
}
