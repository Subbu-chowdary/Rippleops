package graph

import (
	"context"
	"errors"
	"sort"
	"strings"
)

// ErrNotFound means no entity has that id or code. Callers answer 404, the same as for an entity the person may not see.
var ErrNotFound = errors.New("not found")

// Relation is one relationship of an entity, seen from that entity: Direction "out" means entity -[Type]-> Node.
type Relation struct {
	Type       string         `json:"type"`
	Direction  string         `json:"direction"`
	Node       Node           `json:"node"`
	Properties map[string]any `json:"properties,omitempty"`
}

// SourceDoc is a document that mentions an entity: where the knowledge about it came from.
type SourceDoc struct {
	ID          string `json:"id"`
	Title       string `json:"title,omitempty"`
	ConnectorID string `json:"connector_id,omitempty"`
	SourcePath  string `json:"source_path,omitempty"`
	Chunks      int    `json:"chunks"`
}

// EntityDetail is everything the inspector shows for one entity.
type EntityDetail struct {
	Node      Node        `json:"node"`
	Relations []Relation  `json:"relations"`
	Documents []SourceDoc `json:"documents"`
}

// PathResult is the shortest chain of relationships between two entities, in order from From to To.
type PathResult struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Found bool   `json:"found"`
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// HierarchyResult places an entity in the containment tree: its ancestors (root first) and its direct children.
type HierarchyResult struct {
	Node      *Node  `json:"node,omitempty"`
	Ancestors []Node `json:"ancestors"`
	Children  []Node `json:"children"`
}

// Explorer is the focused exploration both stores provide. Chunks never appear: their text is permission-gated and
// served only by search.
type Explorer interface {
	// Entity resolves key by id or code and returns the entity with its relationships and source documents.
	Entity(ctx context.Context, key string) (EntityDetail, error)
	// FindEntities matches q against id, code, name and title, optionally only for some kinds, best match first.
	FindEntities(ctx context.Context, q string, kinds []string, limit int) ([]Node, error)
	// Neighbors returns the entity's direct relationships (both directions), chunks excluded.
	Neighbors(ctx context.Context, id string) ([]Relation, error)
	// ContainmentRoots returns entities that contain others but sit inside nothing (a plant, for example).
	ContainmentRoots(ctx context.Context) ([]Node, error)
}

// ContainmentTypes are the relationships that place a child inside a parent (child -[type]-> parent).
var ContainmentTypes = map[string]bool{"PART_OF": true, "ON_LINE": true, "LOCATED_IN": true, "BELONGS_TO": true}

// MaxPathHops bounds a path search so a request cannot walk the whole graph.
const MaxPathHops = 6

// maxPathVisits bounds the number of entities a path search may expand.
const maxPathVisits = 2000

// FindPath walks outwards from both ends at once (breadth first) and returns the shortest chain, ignoring direction.
func FindPath(ctx context.Context, ex Explorer, from, to string, maxHops int) (PathResult, error) {
	if maxHops <= 0 || maxHops > MaxPathHops {
		maxHops = MaxPathHops
	}
	a, err := ex.Entity(ctx, from)
	if err != nil {
		return PathResult{}, err
	}
	b, err := ex.Entity(ctx, to)
	if err != nil {
		return PathResult{}, err
	}
	out := PathResult{From: a.Node.ID, To: b.Node.ID, Nodes: []Node{}, Edges: []Edge{}}
	if a.Node.ID == b.Node.ID {
		out.Found, out.Nodes = true, []Node{a.Node}
		return out, nil
	}
	type step struct {
		prev string
		edge Edge
	}
	nodes := map[string]Node{a.Node.ID: a.Node, b.Node.ID: b.Node}
	seenA := map[string]step{a.Node.ID: {}}
	seenB := map[string]step{b.Node.ID: {}}
	frontA, frontB := []string{a.Node.ID}, []string{b.Node.ID}
	visits := 0
	meet := ""
	expand := func(front []string, seen, other map[string]step) ([]string, error) {
		next := []string{}
		for _, id := range front {
			rels, err := ex.Neighbors(ctx, id)
			if err != nil {
				return nil, err
			}
			visits++
			for _, r := range rels {
				nid := r.Node.ID
				if _, ok := seen[nid]; ok {
					continue
				}
				e := Edge{ID: id + "-" + r.Type + "-" + nid, Type: r.Type, From: id, To: nid}
				if r.Direction == "in" {
					e = Edge{ID: nid + "-" + r.Type + "-" + id, Type: r.Type, From: nid, To: id}
				}
				seen[nid] = step{prev: id, edge: e}
				nodes[nid] = r.Node
				if _, ok := other[nid]; ok && meet == "" {
					meet = nid
				}
				next = append(next, nid)
			}
			if meet != "" || visits >= maxPathVisits {
				break
			}
		}
		return next, nil
	}
	for hop := 0; hop < maxHops && meet == "" && visits < maxPathVisits; hop++ {
		var err error
		if len(frontA) <= len(frontB) {
			frontA, err = expand(frontA, seenA, seenB)
		} else {
			frontB, err = expand(frontB, seenB, seenA)
		}
		if err != nil {
			return out, err
		}
		if len(frontA) == 0 || len(frontB) == 0 {
			break
		}
	}
	if meet == "" {
		return out, nil
	}
	// Walk back to the start, then forward to the end.
	var left []string
	var leftEdges []Edge
	for id := meet; id != a.Node.ID; {
		s := seenA[id]
		left = append([]string{s.prev}, left...)
		leftEdges = append([]Edge{s.edge}, leftEdges...)
		id = s.prev
	}
	chain := append(left, meet)
	edges := leftEdges
	for id := meet; id != b.Node.ID; {
		s := seenB[id]
		chain = append(chain, s.prev)
		edges = append(edges, s.edge)
		id = s.prev
	}
	if len(edges) > maxHops {
		return out, nil
	}
	for _, id := range chain {
		out.Nodes = append(out.Nodes, nodes[id])
	}
	out.Edges, out.Found = edges, true
	return out, nil
}

// Hierarchy places key in the containment tree. With no key it returns the roots: entities that contain others but
// are inside nothing (a plant, for example).
func Hierarchy(ctx context.Context, ex Explorer, key string) (HierarchyResult, error) {
	out := HierarchyResult{Ancestors: []Node{}, Children: []Node{}}
	if strings.TrimSpace(key) == "" {
		r, err := ex.ContainmentRoots(ctx)
		if err != nil {
			return out, err
		}
		out.Children = r
		return out, nil
	}
	d, err := ex.Entity(ctx, key)
	if err != nil {
		return out, err
	}
	node := d.Node
	out.Node = &node
	for _, r := range d.Relations {
		if r.Direction == "in" && ContainmentTypes[r.Type] {
			out.Children = append(out.Children, r.Node)
		}
	}
	sortNodes(out.Children)
	// Walk up through the first parent at each level; a cycle or a very deep chain stops the walk.
	seen := map[string]bool{node.ID: true}
	cur := d.Relations
	for depth := 0; depth < 12; depth++ {
		var parent *Node
		for _, r := range cur {
			if r.Direction == "out" && ContainmentTypes[r.Type] && !seen[r.Node.ID] {
				p := r.Node
				parent = &p
				break
			}
		}
		if parent == nil {
			break
		}
		seen[parent.ID] = true
		out.Ancestors = append([]Node{*parent}, out.Ancestors...)
		if cur, err = ex.Neighbors(ctx, parent.ID); err != nil {
			return out, err
		}
	}
	return out, nil
}

// publicProps drops what entity views must never return: chunk text, embeddings and access lists.
func publicProps(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch k {
		case "text", "embedding", "principals":
			continue
		}
		out[k] = v
	}
	return out
}

func publicNode(n Node) Node {
	n.Properties = publicProps(n.Properties)
	if n.Properties == nil {
		n.Properties = map[string]any{}
	}
	n.Properties["id"] = n.ID
	if len(n.Labels) == 0 {
		n.Labels = []string{"Entity"}
	}
	return n
}

func hasKind(n Node, kinds []string) bool {
	if len(kinds) == 0 {
		return true
	}
	for _, l := range n.Labels {
		for _, k := range kinds {
			if strings.EqualFold(l, k) {
				return true
			}
		}
	}
	return false
}

// matchScore ranks a search hit: exact id or code, then a prefix, then anywhere. 0 means no match.
func matchScore(n Node, q string) int {
	best := 0
	for _, f := range []string{n.ID, str(n.Properties["code"]), str(n.Properties["name"]), str(n.Properties["title"])} {
		f = strings.ToLower(f)
		switch {
		case f == "":
		case f == q:
			best = max(best, 3)
		case strings.HasPrefix(f, q):
			best = max(best, 2)
		case strings.Contains(f, q):
			best = max(best, 1)
		}
	}
	return best
}

func rankHits(hits []Node, q string, limit int) []Node {
	type scored struct {
		n Node
		s int
	}
	all := make([]scored, 0, len(hits))
	for _, n := range hits {
		if s := matchScore(n, q); s > 0 {
			all = append(all, scored{n, s})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].s != all[j].s {
			return all[i].s > all[j].s
		}
		return displayName(all[i].n) < displayName(all[j].n)
	})
	out := []Node{}
	for i, h := range all {
		if i >= limit {
			break
		}
		out = append(out, publicNode(h.n))
	}
	return out
}

func displayName(n Node) string {
	for _, k := range []string{"name", "title", "code"} {
		if s := str(n.Properties[k]); s != "" {
			return strings.ToLower(s)
		}
	}
	return strings.ToLower(n.ID)
}

func sortNodes(ns []Node) {
	sort.SliceStable(ns, func(i, j int) bool { return displayName(ns[i]) < displayName(ns[j]) })
}

func sortRelations(rs []Relation) {
	sort.SliceStable(rs, func(i, j int) bool {
		if rs[i].Direction != rs[j].Direction {
			return rs[i].Direction > rs[j].Direction // out before in
		}
		if rs[i].Type != rs[j].Type {
			return rs[i].Type < rs[j].Type
		}
		return displayName(rs[i].Node) < displayName(rs[j].Node)
	})
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
