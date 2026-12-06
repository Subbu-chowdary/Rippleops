package graph

import (
	"context"
	"sort"
	"strings"
)

var _ Explorer = (*MemoryStore)(nil)

// resolveLocked finds an entity by id, then by code. Chunks are never resolved. Callers hold s.mu.
func (s *MemoryStore) resolveLocked(key string) (Node, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Node{}, false
	}
	if n, ok := s.nodes[key]; ok && !isChunkNode(n) {
		return n, true
	}
	for _, n := range s.nodes {
		if c, _ := n.Properties["code"].(string); c != "" && strings.EqualFold(c, key) && !isChunkNode(n) {
			return n, true
		}
	}
	return Node{}, false
}

func (s *MemoryStore) neighborsLocked(id string) []Relation {
	out := []Relation{}
	for _, e := range s.edges {
		var other, dir string
		switch id {
		case e.From:
			other, dir = e.To, "out"
		case e.To:
			other, dir = e.From, "in"
		default:
			continue
		}
		n, ok := s.nodes[other]
		if !ok || isChunkNode(n) {
			continue
		}
		var props map[string]any
		if len(e.Properties) > 0 {
			props = publicProps(e.Properties)
		}
		out = append(out, Relation{Type: e.Type, Direction: dir, Node: publicNode(n), Properties: props})
	}
	sortRelations(out)
	return out
}

func (s *MemoryStore) Neighbors(ctx context.Context, id string) ([]Relation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.neighborsLocked(id), nil
}

func (s *MemoryStore) Entity(ctx context.Context, key string) (EntityDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.resolveLocked(key)
	if !ok {
		return EntityDetail{}, ErrNotFound
	}
	d := EntityDetail{Node: publicNode(n), Relations: s.neighborsLocked(n.ID), Documents: []SourceDoc{}}
	// Documents whose chunks mention this entity, and how many chunks do.
	docOf := map[string]string{}
	for _, e := range s.edges {
		if e.Type == "FROM" {
			docOf[e.From] = e.To
		}
	}
	count := map[string]int{}
	for _, e := range s.edges {
		if e.Type == "MENTIONS" && e.To == n.ID {
			if doc, ok := docOf[e.From]; ok {
				count[doc]++
			}
		}
	}
	for id, c := range count {
		doc := s.nodes[id]
		d.Documents = append(d.Documents, SourceDoc{
			ID: id, Title: str(doc.Properties["title"]), ConnectorID: str(doc.Properties["connector_id"]),
			SourcePath: str(doc.Properties["source_path"]), Chunks: c,
		})
	}
	sort.Slice(d.Documents, func(i, j int) bool {
		if d.Documents[i].Chunks != d.Documents[j].Chunks {
			return d.Documents[i].Chunks > d.Documents[j].Chunks
		}
		return d.Documents[i].ID < d.Documents[j].ID
	})
	return d, nil
}

func (s *MemoryStore) FindEntities(ctx context.Context, q string, kinds []string, limit int) ([]Node, error) {
	q = strings.ToLower(strings.TrimSpace(q))
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	hits := []Node{}
	for _, n := range s.nodes {
		if isChunkNode(n) || !hasKind(n, kinds) {
			continue
		}
		if q == "" || matchScore(n, q) > 0 {
			hits = append(hits, n)
		}
	}
	if q == "" {
		sortNodes(hits)
		out := []Node{}
		for i, n := range hits {
			if i >= limit {
				break
			}
			out = append(out, publicNode(n))
		}
		return out, nil
	}
	return rankHits(hits, q, limit), nil
}

func (s *MemoryStore) ContainmentRoots(ctx context.Context) ([]Node, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hasParent, hasChild := map[string]bool{}, map[string]bool{}
	for _, e := range s.edges {
		if ContainmentTypes[e.Type] {
			hasParent[e.From] = true
			hasChild[e.To] = true
		}
	}
	out := []Node{}
	for id := range hasChild {
		if n, ok := s.nodes[id]; ok && !hasParent[id] && !isChunkNode(n) {
			out = append(out, publicNode(n))
		}
	}
	sortNodes(out)
	return out, nil
}
