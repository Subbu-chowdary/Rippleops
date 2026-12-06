package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

// explorer returns this organisation's store as an Explorer, or answers 501 when the backend has none.
func (s *Server) explorer(w http.ResponseWriter, r *http.Request) (graph.Explorer, bool) {
	store, _, err := s.storeFor(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}
	ex, ok := store.(graph.Explorer)
	if !ok {
		http.Error(w, "exploration unsupported on this backend", http.StatusNotImplemented)
		return nil, false
	}
	return ex, true
}

// writeExploreErr answers an unknown entity with 404 (the same answer as one the person may not see).
func writeExploreErr(w http.ResponseWriter, err error) {
	if errors.Is(err, graph.ErrNotFound) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

// GET /v1/graph/entity?id= — one entity, its relationships both ways and the documents that mention it.
func (s *Server) entity(w http.ResponseWriter, r *http.Request) {
	ex, ok := s.explorer(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	d, err := ex.Entity(r.Context(), id)
	if err != nil {
		writeExploreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// GET /v1/graph/entities?q=&kind=Machine&kind=Part&limit= — entities by name, code or id, best match first.
func (s *Server) entities(w http.ResponseWriter, r *http.Request) {
	ex, ok := s.explorer(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	hits, err := ex.FindEntities(r.Context(), q.Get("q"), q["kind"], limit)
	if err != nil {
		writeExploreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entities": hits})
}

// GET /v1/graph/path?from=&to=&max_hops= — the shortest chain of relationships between two entities.
func (s *Server) path(w http.ResponseWriter, r *http.Request) {
	ex, ok := s.explorer(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	from, to := strings.TrimSpace(q.Get("from")), strings.TrimSpace(q.Get("to"))
	if from == "" || to == "" {
		http.Error(w, "from and to required", http.StatusBadRequest)
		return
	}
	hops, _ := strconv.Atoi(q.Get("max_hops"))
	p, err := graph.FindPath(r.Context(), ex, from, to, hops)
	if err != nil {
		writeExploreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// GET /v1/graph/hierarchy?id= — where an entity sits in the containment tree; with no id, the roots.
func (s *Server) hierarchy(w http.ResponseWriter, r *http.Request) {
	ex, ok := s.explorer(w, r)
	if !ok {
		return
	}
	h, err := graph.Hierarchy(r.Context(), ex, r.URL.Query().Get("id"))
	if err != nil {
		writeExploreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

// filterNeighborhood keeps only the kinds and relationship types asked for. The seed always stays, and so does any
// node still joined to something kept, so the view never shows a floating entity.
func filterNeighborhood(nb NeighborhoodResponse, kinds, rels []string) NeighborhoodResponse {
	if len(kinds) == 0 && len(rels) == 0 {
		return nb
	}
	want := func(list []string, v string) bool {
		for _, x := range list {
			if strings.EqualFold(x, v) {
				return true
			}
		}
		return false
	}
	keep := map[string]bool{}
	for _, n := range nb.Nodes {
		if n.ID == nb.Seed || n.Properties["code"] == nb.Seed {
			keep[n.ID] = true
			continue
		}
		if len(kinds) == 0 {
			keep[n.ID] = true
			continue
		}
		for _, l := range n.Labels {
			if want(kinds, l) {
				keep[n.ID] = true
			}
		}
	}
	edges := []graph.Edge{}
	linked := map[string]bool{}
	for _, e := range nb.Edges {
		if keep[e.From] && keep[e.To] && (len(rels) == 0 || want(rels, e.Type)) {
			edges = append(edges, e)
			linked[e.From], linked[e.To] = true, true
		}
	}
	nodes := []graph.Node{}
	for _, n := range nb.Nodes {
		if keep[n.ID] && (linked[n.ID] || n.ID == nb.Seed || n.Properties["code"] == nb.Seed) {
			nodes = append(nodes, n)
		}
	}
	nb.Nodes, nb.Edges = nodes, edges
	return nb
}
