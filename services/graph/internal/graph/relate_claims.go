//go:build relate

package graph

import (
	"context"
	"fmt"
	"strings"
	"time"

	relate "github.com/relatedb/relate/clients/go"
)

// ListContradictionsFilter returns dual-live claim conflict groups. Unresolved only unless includeResolved.
func (s *RelateStore) ListContradictionsFilter(ctx context.Context, subject string, includeResolved bool) ([]map[string]any, error) {
	res, err := s.query(`
MATCH (a:Claim)-[r:CONTRADICTS]->(b:Claim)
WHERE ($all OR coalesce(r.status, 'unresolved') = 'unresolved')
  AND ($subject = '' OR toLower(a.subject) = $subject)
RETURN a.id, b.id, a.subject, a.predicate, a.object, b.object,
       coalesce(r.status, 'unresolved'), a.verification_state, b.verification_state, a.doc_id, b.doc_id`,
		map[string]any{"all": includeResolved, "subject": strings.ToLower(strings.TrimSpace(subject))})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, row := range res.Rows {
		aID, bID := asString(row[0]), asString(row[1])
		aObj, bObj := row[4], row[5]
		aState, bState := asString(row[7]), asString(row[8])
		aDoc, bDoc := asString(row[9]), asString(row[10])
		// Both directions are stored; report each pair once with a stable order.
		if aID > bID {
			aID, bID, aObj, bObj, aState, bState, aDoc, bDoc = bID, aID, bObj, aObj, bState, aState, bDoc, aDoc
		}
		id := "conflict:" + aID + ":" + bID
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, map[string]any{
			"conflict_id": id,
			"status":      asString(row[6]),
			"subject":     row[2],
			"predicate":   row[3],
			"values":      []any{aObj, bObj},
			"claims": []map[string]any{
				{"id": aID, "properties": map[string]any{"subject": row[2], "predicate": row[3], "object": aObj, "verification_state": aState, "doc_id": aDoc}},
				{"id": bID, "properties": map[string]any{"subject": row[2], "predicate": row[3], "object": bObj, "verification_state": bState, "doc_id": bDoc}},
			},
		})
	}
	return out, nil
}

// ListContradictions lists unresolved conflicts.
func (s *RelateStore) ListContradictions(ctx context.Context, subject string) ([]map[string]any, error) {
	return s.ListContradictionsFilter(ctx, subject, false)
}

// ResolveContradiction records an operator decision. prefer_a/prefer_b/scope_both resolve the conflict;
// escalate keeps it unresolved so confirmation stays blocked until an owner decides.
func (s *RelateStore) ResolveContradiction(ctx context.Context, conflictID, resolution, note string) (map[string]any, error) {
	parts := strings.Split(conflictID, ":")
	if len(parts) != 3 || parts[0] != "conflict" {
		return nil, fmt.Errorf("invalid conflict_id")
	}
	a, b := parts[1], parts[2]
	now := time.Now().UTC().Format(time.RFC3339)
	status := "resolved"
	stateA, stateB := "human_reviewed", "human_reviewed"
	var winner, loser string
	switch resolution {
	case "prefer_a":
		stateA, stateB, winner, loser = "human_verified", "superseded", a, b
	case "prefer_b":
		stateA, stateB, winner, loser = "superseded", "human_verified", b, a
	case "escalate":
		status, stateA, stateB = "unresolved", "escalated", "escalated"
	case "scope_both":
	default:
		return nil, fmt.Errorf("unknown resolution %q", resolution)
	}

	err := s.withConn(func(conn *relate.Connection) error {
		res, err := conn.QueryParams(`MATCH (a:Claim {id: $a}), (b:Claim {id: $b}) RETURN count(*)`, map[string]any{"a": a, "b": b})
		if err != nil {
			return err
		}
		if len(res.Rows) == 0 || asInt(res.Rows[0][0]) == 0 {
			return fmt.Errorf("claims not found")
		}
		if _, err := conn.QueryParams(`
MATCH (a:Claim {id: $a})-[r:CONTRADICTS]-(b:Claim {id: $b})
SET r.status = $status, r.resolution = $resolution, r.resolved_at = $now, r.resolution_note = $note`,
			map[string]any{"a": a, "b": b, "status": status, "resolution": resolution, "now": now, "note": note}); err != nil {
			return err
		}
		for id, st := range map[string]string{a: stateA, b: stateB} {
			if _, err := conn.QueryParams(`MATCH (c:Claim {id: $id}) SET c.verification_state = $st`, map[string]any{"id": id, "st": st}); err != nil {
				return err
			}
		}
		if winner != "" {
			if _, err := conn.QueryParams(`
MATCH (w:Claim {id: $w}), (l:Claim {id: $l})
MERGE (w)-[r:SUPERSEDES]->(l)
SET r.resolved_at = $now`, map[string]any{"w": winner, "l": loser, "now": now}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"conflict_id": conflictID, "resolution": resolution, "status": status, "resolved_at": now}, nil
}
