//go:build relate

package graph

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	relate "github.com/relatedb/relate/clients/go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

// RelateStore is the production graph backend (single writer).
type RelateStore struct {
	db   *relate.Database
	mu   sync.Mutex // serialize connection use
	path string
	log  *slog.Logger
}

// OpenRelate opens a directory store (or :memory: if path is empty / ":memory:").
func OpenRelate(ctx context.Context, storePath string, log *slog.Logger) (Store, error) {
	_, span := otel.Tracer("graph").Start(ctx, "relate.Open")
	defer span.End()

	uri := storePath
	if uri == "" {
		uri = ":memory:"
	}
	if uri != ":memory:" {
		if err := os.MkdirAll(uri, 0o755); err != nil {
			return nil, fmt.Errorf("create store dir: %w", err)
		}
		uri, _ = filepath.Abs(uri)
	}

	db, err := relate.Open(uri)
	if err != nil {
		return nil, fmt.Errorf("relate.Open(%s): %w", uri, err)
	}
	s := &RelateStore{db: db, path: uri, log: log}
	if err := s.ensureSchema(ctx); err != nil {
		db.Close()
		return nil, err
	}
	log.Info("Relate store open", "path", uri)
	return s, nil
}

func (s *RelateStore) Backend() string { return "relate" }
func (s *RelateStore) Path() string    { return s.path }

func (s *RelateStore) Close(ctx context.Context) error {
	if s.db != nil {
		s.db.Close()
		s.db = nil
	}
	return nil
}

func (s *RelateStore) withConn(fn func(*relate.Connection) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	conn, err := s.db.Connect()
	if err != nil {
		return err
	}
	defer conn.Close()
	return fn(conn)
}

func (s *RelateStore) query(cypher string, params map[string]any) (*relate.Result, error) {
	var out *relate.Result
	err := s.withConn(func(conn *relate.Connection) error {
		res, err := conn.QueryParams(cypher, params)
		if err != nil {
			return err
		}
		out = res
		return nil
	})
	return out, err
}

func (s *RelateStore) ensureSchema(ctx context.Context) error {
	_, span := otel.Tracer("graph").Start(ctx, "relate.ensureSchema")
	defer span.End()

	stmts := []string{
		`CREATE CONSTRAINT machine_code IF NOT EXISTS FOR (m:Machine) REQUIRE m.code IS UNIQUE`,
		`CREATE CONSTRAINT part_code IF NOT EXISTS FOR (p:Part) REQUIRE p.code IS UNIQUE`,
		`CREATE CONSTRAINT ticket_id IF NOT EXISTS FOR (t:Ticket) REQUIRE t.id IS UNIQUE`,
		`CREATE CONSTRAINT chunk_id IF NOT EXISTS FOR (c:Chunk) REQUIRE c.id IS UNIQUE`,
		`CREATE CONSTRAINT wo_id IF NOT EXISTS FOR (w:WorkOrder) REQUIRE w.id IS UNIQUE`,
		`CREATE FULLTEXT INDEX chunk_text IF NOT EXISTS FOR (c:Chunk) ON EACH [c.text]`,
		"CREATE VECTOR INDEX chunk_embedding IF NOT EXISTS FOR (c:Chunk) ON (c.embedding) OPTIONS {indexConfig: {`vector.dimensions`: 768, `vector.similarity_function`: 'cosine'}}",
	}
	for _, st := range stmts {
		if _, err := s.query(st, nil); err != nil {
			// Some Relate versions may not support all constraint forms yet — log and continue for indexes.
			s.log.Warn("schema statement", "error", err, "cypher", truncate(st, 80))
		}
	}
	return nil
}

func (s *RelateStore) SeedDemo(ctx context.Context) error {
	_, span := otel.Tracer("graph").Start(ctx, "relate.SeedDemo")
	defer span.End()
	batch := DemoPlantBatch()
	return s.UpsertBatch(ctx, batch)
}

func (s *RelateStore) UpsertBatch(ctx context.Context, batch IngestBatch) error {
	ctx, span := otel.Tracer("graph").Start(ctx, "relate.UpsertBatch")
	defer span.End()
	span.SetAttributes(
		attribute.Int("entities", len(batch.Entities)),
		attribute.Int("chunks", len(batch.Chunks)),
		attribute.Int("edges", len(batch.Edges)),
	)

	// Single connection + mutex hold so a batch is not interleaved with other writers.
	return s.withConn(func(conn *relate.Connection) error {
		nodes := append(append([]Node{}, batch.Documents...), batch.DocumentVersions...)
		nodes = append(nodes, batch.Entities...)
		nodes = append(nodes, batch.Claims...)
		for _, n := range nodes {
			if err := s.upsertNodeConn(conn, n); err != nil {
				return err
			}
		}
		for _, c := range batch.Chunks {
			if err := s.upsertChunkConn(conn, c); err != nil {
				return err
			}
		}
		for _, e := range batch.Edges {
			if err := s.upsertEdgeConn(conn, e); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *RelateStore) upsertNode(n Node) error {
	return s.withConn(func(conn *relate.Connection) error {
		return s.upsertNodeConn(conn, n)
	})
}

func (s *RelateStore) upsertNodeConn(conn *relate.Connection, n Node) error {
	label := "Entity"
	if len(n.Labels) > 0 {
		label = n.Labels[0]
	}
	label = sanitizeLabel(label)
	props := map[string]any{"id": n.ID}
	for k, v := range n.Properties {
		props[k] = v
	}

	// Prefer business-key MERGE to respect uniqueness constraints (code / ticket id).
	var cypher string
	params := map[string]any{"id": n.ID, "props": props}
	switch label {
	case "Part", "Machine", "Bin":
		if code, ok := n.Properties["code"].(string); ok && code != "" {
			params["code"] = code
			cypher = fmt.Sprintf(`MERGE (n:%s {code: $code}) SET n += $props, n.id = coalesce(n.id, $id) RETURN n.id`, label)
			break
		}
		fallthrough
	case "Ticket":
		if tid, ok := n.Properties["id"].(string); ok && tid != "" {
			params["tid"] = tid
			cypher = fmt.Sprintf(`MERGE (n:%s {id: $tid}) SET n += $props RETURN n.id`, label)
			break
		}
		fallthrough
	default:
		cypher = fmt.Sprintf(`MERGE (n:%s {id: $id}) SET n += $props RETURN n.id`, label)
	}
	_, err := conn.QueryParams(cypher, params)
	return err
}

func (s *RelateStore) upsertChunk(c ChunkEvidence) error {
	return s.withConn(func(conn *relate.Connection) error {
		return s.upsertChunkConn(conn, c)
	})
}

func (s *RelateStore) upsertChunkConn(conn *relate.Connection, c ChunkEvidence) error {
	params := map[string]any{
		"id": c.ID, "text": c.Text, "language": c.Language, "page": c.Page, "doc_id": c.DocID,
	}
	cypher := `
MERGE (c:Chunk {id: $id})
SET c.text = $text, c.language = $language, c.page = $page, c.doc_id = $doc_id
`
	if len(c.Embedding) > 0 {
		emb := make([]any, len(c.Embedding))
		for i, v := range c.Embedding {
			emb[i] = float64(v)
		}
		params["emb"] = emb
		params["dims"] = len(c.Embedding)
		cypher += `, c.embedding = vector($emb, $dims, FLOAT32)`
	}
	cypher += ` RETURN c.id`
	if _, err := conn.QueryParams(cypher, params); err != nil {
		return err
	}
	if c.DocID != "" {
		_, _ = conn.QueryParams(`
MERGE (d:Document {id: $doc})
MERGE (c:Chunk {id: $cid})
MERGE (c)-[:FROM]->(d)`, map[string]any{"doc": c.DocID, "cid": c.ID})
	}
	for _, m := range c.Mentions {
		_, _ = conn.QueryParams(`
MERGE (c:Chunk {id: $cid})
MERGE (e {id: $mid})
MERGE (c)-[:MENTIONS]->(e)`, map[string]any{"cid": c.ID, "mid": m})
	}
	return nil
}

func (s *RelateStore) upsertEdge(e Edge) error {
	return s.withConn(func(conn *relate.Connection) error {
		return s.upsertEdgeConn(conn, e)
	})
}

func (s *RelateStore) upsertEdgeConn(conn *relate.Connection, e Edge) error {
	props := e.Properties
	if props == nil {
		props = map[string]any{}
	}
	cypher := fmt.Sprintf(`
MERGE (a {id: $from})
MERGE (b {id: $to})
MERGE (a)-[r:%s]->(b)
SET r += $props
RETURN type(r)`, sanitizeRel(e.Type))
	_, err := conn.QueryParams(cypher, map[string]any{"from": e.From, "to": e.To, "props": props})
	return err
}

func (s *RelateStore) HybridSearch(ctx context.Context, query string, embedding []float32, topK int) (EvidenceBundle, error) {
	start := time.Now()
	ctx, span := otel.Tracer("graph").Start(ctx, "relate.HybridSearch")
	defer span.End()
	if topK <= 0 {
		topK = 5
	}

	bundle := EvidenceBundle{Query: query}
	var chunkIDs []string

	if len(embedding) > 0 {
		emb := make([]any, len(embedding))
		for i, v := range embedding {
			emb[i] = float64(v)
		}
		res, err := s.query(`
MATCH (c:Chunk)
SEARCH c IN (VECTOR INDEX chunk_embedding FOR $q LIMIT $k) SCORE AS score
RETURN c.id AS id, c.text AS text, c.page AS page, c.doc_id AS doc_id, c.language AS language, score
ORDER BY score DESC`, map[string]any{"q": emb, "k": topK})
		if err == nil {
			for _, row := range res.Rows {
				ch := ChunkEvidence{
					ID: asString(row[0]), Text: asString(row[1]), Page: asInt(row[2]),
					DocID: asString(row[3]), Language: asString(row[4]),
				}
				bundle.Chunks = append(bundle.Chunks, ch)
				chunkIDs = append(chunkIDs, ch.ID)
			}
		} else {
			s.log.Warn("vector search failed; falling back to fulltext/keyword", "error", err)
		}
	}

	if len(bundle.Chunks) == 0 {
		// Keyword fallback: match query tokens only (no hardcoded plant-term OR bias).
		tokens := keywordTokens(query)
		if len(tokens) == 0 {
			tokens = []string{strings.ToLower(strings.TrimSpace(query))}
		}
		res, err := s.query(`
MATCH (c:Chunk)
WHERE any(t IN $tokens WHERE t <> '' AND toLower(c.text) CONTAINS t)
RETURN c.id, c.text, c.page, c.doc_id, c.language
LIMIT $k`, map[string]any{"tokens": tokens, "k": topK})
		if err != nil {
			return bundle, err
		}
		for _, row := range res.Rows {
			ch := ChunkEvidence{
				ID: asString(row[0]), Text: asString(row[1]), Page: asInt(row[2]),
				DocID: asString(row[3]), Language: asString(row[4]),
			}
			bundle.Chunks = append(bundle.Chunks, ch)
			chunkIDs = append(chunkIDs, ch.ID)
		}
	}

	// Graph expansion from mentioned entities
	if len(chunkIDs) > 0 {
		res, err := s.query(`
MATCH (c:Chunk)-[:MENTIONS]->(m)
WHERE c.id IN $ids
OPTIONAL MATCH (machine:Machine) WHERE machine.id = m.id OR (m)-[:REPORTED_ON]->(machine) OR ()-[:REPORTED_ON]->(m)
WITH c, m,
     CASE WHEN m:Machine THEN m WHEN machine IS NOT NULL THEN machine ELSE null END AS mac
OPTIONAL MATCH (t:Ticket)-[:REPORTED_ON]->(mac)
OPTIONAL MATCH (t)-[:RESOLVED_BY]->(f:Fix)
OPTIONAL MATCH (f)-[:USES_PART]->(p:Part)
OPTIONAL MATCH (p)-[s:STOCKED_IN]->(b:Bin)
OPTIONAL MATCH (mac)-[:OWNED_BY]->(o:Person)
OPTIONAL MATCH (t2:Ticket) WHERE t2.id = m.id OR (c)-[:MENTIONS]->(t2)
RETURN coalesce(mac.code, m.code, m.name, m.id), CASE WHEN mac IS NOT NULL THEN 'Machine' ELSE coalesce(labels(m)[0], 'Entity') END, coalesce(t.id, t2.id), f.id, p.code, s.qty, b.code, o.name`, map[string]any{"ids": chunkIDs})
		if err == nil {
			seenT, seenP, seenPath, seenO := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
			addPath := func(kind, id string) {
				if id == "" || seenPath[kind+":"+id] {
					return
				}
				seenPath[kind+":"+id] = true
				bundle.GraphPath = append(bundle.GraphPath, kind+":"+id)
			}
			for _, row := range res.Rows {
				addPath(asString(row[1]), asString(row[0]))
				if tid := asString(row[2]); tid != "" && !seenT[tid] {
					bundle.TicketIDs = append(bundle.TicketIDs, tid)
					seenT[tid] = true
					addPath("Ticket", tid)
				}
				addPath("Fix", asString(row[3]))
				if pcode := asString(row[4]); pcode != "" && !seenP[pcode] {
					bundle.PartCodes = append(bundle.PartCodes, pcode)
					seenP[pcode] = true
					addPath("Part", pcode)
					bundle.Stock = append(bundle.Stock, StockHit{
						PartCode: pcode, Qty: asInt(row[5]), Bin: asString(row[6]),
					})
				}
				if owner := asString(row[7]); owner != "" && !seenO[owner] {
					seenO[owner] = true
					bundle.Owners = append(bundle.Owners, owner)
				}
			}
		}
	}

	bundle.LatencyMS = time.Since(start).Milliseconds()
	return bundle, nil
}

func (s *RelateStore) CheckInventory(ctx context.Context, partCode string) (StockHit, error) {
	res, err := s.query(`
MATCH (p:Part {code: $code})-[r:STOCKED_IN]->(b:Bin)
RETURN p.code, r.qty, b.code LIMIT 1`, map[string]any{"code": partCode})
	if err != nil {
		return StockHit{}, err
	}
	if len(res.Rows) == 0 {
		return StockHit{}, fmt.Errorf("part not found: %s", partCode)
	}
	return StockHit{PartCode: asString(res.Rows[0][0]), Qty: asInt(res.Rows[0][1]), Bin: asString(res.Rows[0][2])}, nil
}

func (s *RelateStore) CreateWorkOrder(ctx context.Context, wo WorkOrder) (WorkOrder, error) {
	if wo.IdempotencyKey == "" {
		wo.IdempotencyKey = fmt.Sprintf("auto-%d", time.Now().UnixNano())
	}
	if wo.ID == "" {
		wo.ID = fmt.Sprintf("WO-%d", time.Now().UnixNano()%100000000)
	}
	at := time.Now().UTC().Format(time.RFC3339)
	// MERGE on idempotency_key closes the check-then-act race under concurrent confirms.
	res, err := s.query(`
MERGE (w:WorkOrder {idempotency_key: $idem})
ON CREATE SET w.id = $id, w.machine_code = $machine, w.assignee = $assignee, w.due = $due,
    w.description = $desc, w.created_at = $at
ON MATCH SET w.touched_at = $at
WITH w
OPTIONAL MATCH (m:Machine {code: $machine})
FOREACH (_ IN CASE WHEN m IS NULL THEN [] ELSE [1] END | MERGE (w)-[:FOR]->(m))
WITH w
OPTIONAL MATCH (p:Person {name: $assignee})
FOREACH (_ IN CASE WHEN p IS NULL THEN [] ELSE [1] END | MERGE (w)-[:ASSIGNED_TO]->(p))
WITH w
OPTIONAL MATCH (aeExist:ActionEvent {ref: w.id})
FOREACH (_ IN CASE WHEN aeExist IS NULL THEN [1] ELSE [] END |
  CREATE (:ActionEvent {id: $ae, action: 'create_work_order', ref: w.id, at: $at})
)
RETURN w.id`, map[string]any{
		"id": wo.ID, "machine": wo.MachineCode, "assignee": wo.Assignee, "due": wo.Due,
		"desc": wo.Description, "idem": wo.IdempotencyKey,
		"ae": "ae-" + wo.ID, "at": at,
	})
	if err != nil {
		return wo, err
	}
	if len(res.Rows) > 0 {
		wo.ID = asString(res.Rows[0][0])
	}
	return wo, nil
}

func (s *RelateStore) CaptureFix(ctx context.Context, machineCode, faultName, description, technician string) (Node, error) {
	id := fmt.Sprintf("fix-voice-%d", time.Now().UnixNano())
	_, err := s.query(`
CREATE (f:Fix {id: $id, description: $desc, source: 'voice_capture', technician: $tech})
WITH f
OPTIONAL MATCH (m:Machine {code: $machine})
FOREACH (_ IN CASE WHEN m IS NULL THEN [] ELSE [1] END | MERGE (f)-[:APPLIED_ON]->(m))
WITH f
OPTIONAL MATCH (fault:Fault)
WHERE toLower(fault.name) = toLower($fault)
FOREACH (_ IN CASE WHEN fault IS NULL THEN [] ELSE [1] END | MERGE (f)-[:FOR_FAULT]->(fault))
RETURN f.id`, map[string]any{
		"id": id, "desc": description, "tech": technician, "machine": machineCode, "fault": faultName,
	})
	return Node{ID: id, Labels: []string{"Fix"}, Properties: map[string]any{
		"description": description, "technician": technician, "source": "voice_capture",
	}}, err
}

func (s *RelateStore) Schema(ctx context.Context) (SchemaSummary, error) {
	sum := SchemaSummary{Backend: "relate", StorePath: s.path, NodeCounts: map[string]int{}, EdgeCounts: map[string]int{}}
	res, err := s.query(`MATCH (n) UNWIND labels(n) AS l RETURN l, count(*)`, nil)
	if err == nil {
		for _, row := range res.Rows {
			sum.NodeCounts[asString(row[0])] = asInt(row[1])
		}
	}
	res, err = s.query(`MATCH ()-[r]->() RETURN type(r), count(*)`, nil)
	if err == nil {
		for _, row := range res.Rows {
			sum.EdgeCounts[asString(row[0])] = asInt(row[1])
		}
	}
	sum.ChunkCount = sum.NodeCounts["Chunk"]
	return sum, nil
}

func sanitizeLabel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Entity"
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return "Entity"
	}
	return string(out)
}

func sanitizeRel(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return "RELATED_TO"
	}
	return string(out)
}

func asString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func asInt(v any) int {
	switch t := v.(type) {
	case nil:
		return 0
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	default:
		return 0
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func keywordTokens(query string) []string {
	raw := strings.Fields(strings.ToLower(query))
	out := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, t := range raw {
		t = strings.Trim(t, ".,!?;:\"'`()[]{}")
		if len(t) < 2 || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func (s *RelateStore) Lineage(ctx context.Context, seed, direction string, hops int) (LineageBundle, error) {
	_, span := otel.Tracer("graph").Start(ctx, "relate.Lineage")
	defer span.End()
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

	// Portable expand: fetch neighborhood iteratively via id/code match.
	frontier := []string{seed}
	seenN := map[string]bool{}
	seenE := map[string]bool{}
	for depth := 0; depth < hops; depth++ {
		next := []string{}
		for _, id := range frontier {
			res, err := s.query(`
MATCH (a) WHERE a.id = $id OR a.code = $id
OPTIONAL MATCH (a)-[r]->(b)
OPTIONAL MATCH (c)-[r2]->(a)
RETURN a.id, labels(a), a.code, a.name,
       type(r), b.id, labels(b), b.code, b.name,
       type(r2), c.id, labels(c), c.code, c.name`, map[string]any{"id": id})
			if err != nil {
				return bundle, err
			}
			for _, row := range res.Rows {
				addLineageNode(&bundle, seenN, &next, asString(row[0]), asStringSliceRow(row[1]), asString(row[2]), asString(row[3]))
				rel := asString(row[4])
				bid := asString(row[5])
				if rel != "" && bid != "" && (dir == "down" || dir == "both" || dir == "") {
					ek := asString(row[0]) + "-" + rel + "-" + bid
					if !seenE[ek] {
						seenE[ek] = true
						bundle.Edges = append(bundle.Edges, Edge{ID: ek, Type: rel, From: asString(row[0]), To: bid})
					}
					addLineageNode(&bundle, seenN, &next, bid, asStringSliceRow(row[6]), asString(row[7]), asString(row[8]))
				}
				rel2 := asString(row[9])
				cid := asString(row[10])
				if rel2 != "" && cid != "" && (dir == "up" || dir == "both" || dir == "") {
					ek := cid + "-" + rel2 + "-" + asString(row[0])
					if !seenE[ek] {
						seenE[ek] = true
						bundle.Edges = append(bundle.Edges, Edge{ID: ek, Type: rel2, From: cid, To: asString(row[0])})
					}
					addLineageNode(&bundle, seenN, &next, cid, asStringSliceRow(row[11]), asString(row[12]), asString(row[13]))
				}
			}
		}
		frontier = next
		if len(frontier) == 0 {
			break
		}
	}
	// Unknown seed → empty bundle (no invented demo nodes).
	return bundle, nil
}

func addLineageNode(bundle *LineageBundle, seen map[string]bool, next *[]string, id string, labels []string, code, name string) {
	if id == "" || seen[id] {
		return
	}
	seen[id] = true
	props := map[string]any{"id": id}
	if code != "" {
		props["code"] = code
	}
	if name != "" {
		props["name"] = name
	}
	if len(labels) == 0 {
		labels = []string{"Entity"}
	}
	bundle.Nodes = append(bundle.Nodes, Node{ID: id, Labels: labels, Properties: props})
	*next = append(*next, id)
}

func asStringSliceRow(v any) []string {
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s := asString(x)
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return t
	default:
		s := asString(v)
		if s == "" {
			return nil
		}
		return []string{s}
	}
}

// Overview ranks entities by relationship count and returns the top `limit` with their properties.
func (s *RelateStore) Overview(ctx context.Context, limit int) (OverviewBundle, error) {
	_, span := otel.Tracer("graph").Start(ctx, "relate.Overview")
	defer span.End()
	out := OverviewBundle{}
	if limit <= 0 {
		limit = 120
	}
	res, err := s.query(`MATCH (n) WHERE NOT "Chunk" IN labels(n) RETURN count(*)`, nil)
	if err == nil && len(res.Rows) > 0 {
		out.TotalNodes = asInt(res.Rows[0][0])
	}
	res, err = s.query(`MATCH (a)-[r]->(b) WHERE NOT "Chunk" IN labels(a) AND NOT "Chunk" IN labels(b) RETURN count(*)`, nil)
	if err == nil && len(res.Rows) > 0 {
		out.TotalEdges = asInt(res.Rows[0][0])
	}
	res, err = s.query(`
MATCH (n) WHERE NOT "Chunk" IN labels(n)
OPTIONAL MATCH (n)-[r]-(m) WHERE NOT "Chunk" IN labels(m)
RETURN n.id, labels(n), properties(n), count(r) AS deg
ORDER BY deg DESC LIMIT $limit`, map[string]any{"limit": limit})
	if err != nil {
		return out, err
	}
	ids := []any{}
	for _, row := range res.Rows {
		id := asString(row[0])
		if id == "" {
			continue
		}
		props := map[string]any{}
		if m, ok := row[2].(map[string]any); ok {
			for k, v := range m {
				props[k] = v
			}
		}
		props["id"] = id
		labels := asStringSliceRow(row[1])
		if len(labels) == 0 {
			labels = []string{"Entity"}
		}
		out.Nodes = append(out.Nodes, Node{ID: id, Labels: labels, Properties: props})
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	res, err = s.query(`MATCH (a)-[r]->(b) WHERE a.id IN $ids AND b.id IN $ids RETURN a.id, type(r), b.id`, map[string]any{"ids": ids})
	if err != nil {
		return out, err
	}
	for _, row := range res.Rows {
		a, t, b := asString(row[0]), asString(row[1]), asString(row[2])
		out.Edges = append(out.Edges, Edge{ID: a + "-" + t + "-" + b, Type: t, From: a, To: b})
	}
	// A document is connected to what it talks about through its chunks. Chunks are hidden from the overview, so show
	// that as one document -> entity "MENTIONS" link. Without it every document would float alone.
	res, err = s.query(`MATCH (d:Document)<-[:FROM]-(c:Chunk)-[:MENTIONS]->(e) WHERE d.id IN $ids AND e.id IN $ids RETURN DISTINCT d.id, e.id`, map[string]any{"ids": ids})
	if err == nil {
		for _, row := range res.Rows {
			d, e := asString(row[0]), asString(row[1])
			out.Edges = append(out.Edges, Edge{ID: "d-" + d + "-" + e, Type: "MENTIONS", From: d, To: e})
		}
	}
	return out, nil
}

// RelationshipSummary aggregates relationships by kind and type in the engine, so it scales with the graph, not the browser.
func (s *RelateStore) RelationshipSummary(ctx context.Context) ([]RelationshipGroup, error) {
	_, span := otel.Tracer("graph").Start(ctx, "relate.RelationshipSummary")
	defer span.End()
	counts := map[RelationshipGroup]int{}
	first := func(v any) string {
		if l := asStringSliceRow(v); len(l) > 0 {
			return l[0]
		}
		return "Entity"
	}
	res, err := s.query(`MATCH (a)-[r]->(b) WHERE NOT "Chunk" IN labels(a) AND NOT "Chunk" IN labels(b) RETURN labels(a), type(r), labels(b), count(*)`, nil)
	if err != nil {
		return nil, err
	}
	for _, row := range res.Rows {
		counts[RelationshipGroup{SourceKind: first(row[0]), Type: asString(row[1]), TargetKind: first(row[2])}] += asInt(row[3])
	}
	res, err = s.query(`MATCH (d:Document)<-[:FROM]-(c:Chunk)-[:MENTIONS]->(e) WHERE NOT "Chunk" IN labels(e) RETURN DISTINCT d.id, e.id, labels(e)`, nil)
	if err == nil {
		for _, row := range res.Rows {
			counts[RelationshipGroup{SourceKind: "Document", Type: "MENTIONS", TargetKind: first(row[2])}]++
		}
	}
	return sortedGroups(counts), nil
}
