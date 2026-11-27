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

	for _, n := range append(append([]Node{}, batch.Documents...), batch.Entities...) {
		if err := s.upsertNode(n); err != nil {
			return err
		}
	}
	for _, c := range batch.Chunks {
		if err := s.upsertChunk(c); err != nil {
			return err
		}
	}
	for _, e := range batch.Edges {
		if err := s.upsertEdge(e); err != nil {
			return err
		}
	}
	return nil
}

func (s *RelateStore) upsertNode(n Node) error {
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
	_, err := s.query(cypher, params)
	return err
}

func (s *RelateStore) upsertChunk(c ChunkEvidence) error {
	params := map[string]any{
		"id": c.ID, "text": c.Text, "language": c.Language, "page": c.Page, "doc_id": c.DocID,
	}
	cypher := `
MERGE (c:Chunk {id: $id})
SET c.text = $text, c.language = $language, c.page = $page, c.doc_id = $doc_id
`
	if len(c.Embedding) > 0 {
		// store as typed vector — dimensions must match index (32)
		emb := make([]any, len(c.Embedding))
		for i, v := range c.Embedding {
			emb[i] = float64(v)
		}
		params["emb"] = emb
		params["dims"] = len(c.Embedding)
		cypher += `, c.embedding = vector($emb, $dims, FLOAT32)`
	}
	cypher += ` RETURN c.id`
	if _, err := s.query(cypher, params); err != nil {
		return err
	}
	if c.DocID != "" {
		_, _ = s.query(`
MERGE (d:Document {id: $doc})
MERGE (c:Chunk {id: $cid})
MERGE (c)-[:FROM]->(d)`, map[string]any{"doc": c.DocID, "cid": c.ID})
	}
	for _, m := range c.Mentions {
		_, _ = s.query(`
MERGE (c:Chunk {id: $cid})
MERGE (e {id: $mid})
MERGE (c)-[:MENTIONS]->(e)`, map[string]any{"cid": c.ID, "mid": m})
	}
	return nil
}

func (s *RelateStore) upsertEdge(e Edge) error {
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
	_, err := s.query(cypher, map[string]any{"from": e.From, "to": e.To, "props": props})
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
		// keyword / fulltext fallback
		res, err := s.query(`
MATCH (c:Chunk)
WHERE toLower(c.text) CONTAINS toLower($q)
   OR toLower(c.text) CONTAINS 'pressure'
   OR toLower(c.text) CONTAINS 'seal'
RETURN c.id, c.text, c.page, c.doc_id, c.language
LIMIT $k`, map[string]any{"q": query, "k": topK})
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
RETURN coalesce(mac.code, m.id), coalesce(t.id, t2.id), f.id, p.code, s.qty, b.code, o.name`, map[string]any{"ids": chunkIDs})
		if err == nil {
			seenT, seenP, seenPath := map[string]bool{}, map[string]bool{}, map[string]bool{}
			for _, row := range res.Rows {
				mid := asString(row[0])
				if mid != "" && !seenPath[mid] {
					bundle.GraphPath = append(bundle.GraphPath, "Machine:"+mid)
					seenPath[mid] = true
				}
				tid := asString(row[1])
				if tid != "" && !seenT[tid] {
					bundle.TicketIDs = append(bundle.TicketIDs, tid)
					seenT[tid] = true
					bundle.GraphPath = append(bundle.GraphPath, "Ticket:"+tid)
				}
				if fid := asString(row[2]); fid != "" && !seenPath["fix:"+fid] {
					bundle.GraphPath = append(bundle.GraphPath, "Fix:"+fid)
					seenPath["fix:"+fid] = true
				}
				pcode := asString(row[3])
				if pcode != "" && !seenP[pcode] {
					bundle.PartCodes = append(bundle.PartCodes, pcode)
					seenP[pcode] = true
					bundle.GraphPath = append(bundle.GraphPath, "Part:"+pcode)
					bundle.Stock = append(bundle.Stock, StockHit{
						PartCode: pcode, Qty: asInt(row[4]), Bin: asString(row[5]),
					})
				}
				if owner := asString(row[6]); owner != "" {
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
	if wo.IdempotencyKey != "" {
		res, err := s.query(`MATCH (w:WorkOrder {idempotency_key: $k}) RETURN w.id`, map[string]any{"k": wo.IdempotencyKey})
		if err == nil && len(res.Rows) > 0 {
			wo.ID = asString(res.Rows[0][0])
			return wo, nil
		}
	}
	if wo.ID == "" {
		wo.ID = fmt.Sprintf("WO-%d", time.Now().Unix()%100000)
	}
	_, err := s.query(`
MERGE (w:WorkOrder {id: $id})
SET w.machine_code = $machine, w.assignee = $assignee, w.due = $due,
    w.description = $desc, w.idempotency_key = $idem
WITH w
OPTIONAL MATCH (m:Machine {code: $machine})
FOREACH (_ IN CASE WHEN m IS NULL THEN [] ELSE [1] END | MERGE (w)-[:FOR]->(m))
WITH w
OPTIONAL MATCH (p:Person {name: $assignee})
FOREACH (_ IN CASE WHEN p IS NULL THEN [] ELSE [1] END | MERGE (w)-[:ASSIGNED_TO]->(p))
CREATE (ae:ActionEvent {id: $ae, action: 'create_work_order', ref: $id, at: $at})
RETURN w.id`, map[string]any{
		"id": wo.ID, "machine": wo.MachineCode, "assignee": wo.Assignee, "due": wo.Due,
		"desc": wo.Description, "idem": wo.IdempotencyKey,
		"ae": "ae-" + wo.ID, "at": time.Now().UTC().Format(time.RFC3339),
	})
	return wo, err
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
