//go:build relate

package graph

import (
	"context"
	"sort"
	"strings"
)

var _ Explorer = (*RelateStore)(nil)

func rowNode(id any, labels any, props any) Node {
	n := Node{ID: asString(id), Labels: asStringSliceRow(labels), Properties: map[string]any{}}
	if m, ok := props.(map[string]any); ok {
		for k, v := range m {
			n.Properties[k] = v
		}
	}
	return publicNode(n)
}

func containmentList() []any {
	out := []any{}
	for t := range ContainmentTypes {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].(string) < out[j].(string) })
	return out
}

func (s *RelateStore) resolve(key string) (Node, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Node{}, false, nil
	}
	res, err := s.query(`MATCH (n) WHERE (n.id = $k OR n.code = $k) AND NOT "Chunk" IN labels(n) RETURN n.id, labels(n), properties(n) LIMIT 5`, map[string]any{"k": key})
	if err != nil {
		return Node{}, false, err
	}
	var byCode *Node
	for _, row := range res.Rows {
		n := rowNode(row[0], row[1], row[2])
		if n.ID == key {
			return n, true, nil
		}
		if byCode == nil {
			byCode = &n
		}
	}
	if byCode != nil {
		return *byCode, true, nil
	}
	return Node{}, false, nil
}

func (s *RelateStore) Neighbors(ctx context.Context, id string) ([]Relation, error) {
	out := []Relation{}
	for _, q := range []struct{ dir, cypher string }{
		{"out", `MATCH (a)-[r]->(b) WHERE a.id = $id AND NOT "Chunk" IN labels(b) RETURN type(r), b.id, labels(b), properties(b), properties(r)`},
		{"in", `MATCH (b)-[r]->(a) WHERE a.id = $id AND NOT "Chunk" IN labels(b) RETURN type(r), b.id, labels(b), properties(b), properties(r)`},
	} {
		res, err := s.query(q.cypher, map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		for _, row := range res.Rows {
			if asString(row[1]) == "" {
				continue
			}
			rel := Relation{Type: asString(row[0]), Direction: q.dir, Node: rowNode(row[1], row[2], row[3])}
			if m, ok := row[4].(map[string]any); ok && len(m) > 0 {
				rel.Properties = publicProps(m)
			}
			out = append(out, rel)
		}
	}
	sortRelations(out)
	return out, nil
}

func (s *RelateStore) Entity(ctx context.Context, key string) (EntityDetail, error) {
	n, ok, err := s.resolve(key)
	if err != nil {
		return EntityDetail{}, err
	}
	if !ok {
		return EntityDetail{}, ErrNotFound
	}
	rels, err := s.Neighbors(ctx, n.ID)
	if err != nil {
		return EntityDetail{}, err
	}
	d := EntityDetail{Node: n, Relations: rels, Documents: []SourceDoc{}}
	res, err := s.query(`MATCH (d:Document)<-[:FROM]-(c:Chunk)-[:MENTIONS]->(e) WHERE e.id = $id
RETURN d.id, d.title, d.connector_id, d.source_path, count(c) AS n ORDER BY n DESC LIMIT 25`, map[string]any{"id": n.ID})
	if err != nil {
		return d, err
	}
	for _, row := range res.Rows {
		if id := asString(row[0]); id != "" {
			d.Documents = append(d.Documents, SourceDoc{ID: id, Title: asString(row[1]), ConnectorID: asString(row[2]), SourcePath: asString(row[3]), Chunks: asInt(row[4])})
		}
	}
	return d, nil
}

// FindEntities filters in the engine (id, code, name or title containing the text) and ranks the hits here.
func (s *RelateStore) FindEntities(ctx context.Context, q string, kinds []string, limit int) ([]Node, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	cypher := `MATCH (n) WHERE NOT "Chunk" IN labels(n) RETURN n.id, labels(n), properties(n) LIMIT 500`
	params := map[string]any{}
	if q != "" {
		cypher = `MATCH (n) WHERE NOT "Chunk" IN labels(n) AND (toLower(n.id) CONTAINS $q OR toLower(n.code) CONTAINS $q OR toLower(n.name) CONTAINS $q OR toLower(n.title) CONTAINS $q)
RETURN n.id, labels(n), properties(n) LIMIT 500`
		params["q"] = q
	}
	res, err := s.query(cypher, params)
	if err != nil {
		return nil, err
	}
	hits := []Node{}
	for _, row := range res.Rows {
		n := rowNode(row[0], row[1], row[2])
		if n.ID != "" && hasKind(n, kinds) {
			hits = append(hits, n)
		}
	}
	if q == "" {
		sortNodes(hits)
		if len(hits) > limit {
			hits = hits[:limit]
		}
		return hits, nil
	}
	return rankHits(hits, q, limit), nil
}

func (s *RelateStore) ContainmentRoots(ctx context.Context) ([]Node, error) {
	types := map[string]any{"types": containmentList()}
	parents, err := s.query(`MATCH (c)-[r]->(p) WHERE type(r) IN $types RETURN DISTINCT p.id`, types)
	if err != nil {
		return nil, err
	}
	children, err := s.query(`MATCH (c)-[r]->(p) WHERE type(r) IN $types RETURN DISTINCT c.id`, types)
	if err != nil {
		return nil, err
	}
	inside := map[string]bool{}
	for _, row := range children.Rows {
		inside[asString(row[0])] = true
	}
	ids := []any{}
	for _, row := range parents.Rows {
		if id := asString(row[0]); id != "" && !inside[id] {
			ids = append(ids, id)
		}
	}
	out := []Node{}
	if len(ids) == 0 {
		return out, nil
	}
	res, err := s.query(`MATCH (n) WHERE n.id IN $ids RETURN n.id, labels(n), properties(n)`, map[string]any{"ids": ids})
	if err != nil {
		return nil, err
	}
	for _, row := range res.Rows {
		out = append(out, rowNode(row[0], row[1], row[2]))
	}
	sortNodes(out)
	return out, nil
}
