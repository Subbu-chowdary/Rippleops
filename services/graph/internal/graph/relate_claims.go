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
OPTIONAL MATCH (da:Document {id: a.doc_id})
OPTIONAL MATCH (db:Document {id: b.doc_id})
RETURN a.id, b.id, a.subject, a.predicate, a.object, b.object,
       coalesce(r.status, 'unresolved'), a.verification_state, b.verification_state, a.doc_id, b.doc_id,
       a.text, b.text, da.title, db.title, a.observed_at, b.observed_at,
       r.resolution, r.resolved_at, r.resolved_by, r.resolution_note`,
		map[string]any{"all": includeResolved, "subject": strings.ToLower(strings.TrimSpace(subject))})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, row := range res.Rows {
		type side struct {
			id, state, doc, text, title, at string
			obj                             any
		}
		a := side{id: asString(row[0]), obj: row[4], state: asString(row[7]), doc: asString(row[9]), text: asString(row[11]), title: asString(row[13]), at: asString(row[15])}
		b := side{id: asString(row[1]), obj: row[5], state: asString(row[8]), doc: asString(row[10]), text: asString(row[12]), title: asString(row[14]), at: asString(row[16])}
		// Both directions are stored; report each pair once with a stable order.
		if a.id > b.id {
			a, b = b, a
		}
		id := "conflict:" + a.id + ":" + b.id
		if seen[id] {
			continue
		}
		seen[id] = true
		claim := func(x side) map[string]any {
			p := map[string]any{"subject": row[2], "predicate": row[3], "object": x.obj, "verification_state": x.state, "doc_id": x.doc}
			for k, v := range map[string]string{"text": x.text, "doc_title": x.title, "observed_at": x.at} {
				if v != "" {
					p[k] = v
				}
			}
			return map[string]any{"id": x.id, "properties": p}
		}
		entry := map[string]any{
			"conflict_id": id,
			"status":      asString(row[6]),
			"subject":     row[2],
			"predicate":   row[3],
			"values":      []any{a.obj, b.obj},
			"claims":      []map[string]any{claim(a), claim(b)},
		}
		for i, k := range []string{"resolution", "resolved_at", "resolved_by", "resolution_note"} {
			if v := asString(row[17+i]); v != "" {
				entry[k] = v
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

// ListContradictions lists unresolved conflicts.
func (s *RelateStore) ListContradictions(ctx context.Context, subject string) ([]map[string]any, error) {
	return s.ListContradictionsFilter(ctx, subject, false)
}

// ResolveContradiction records an operator decision. prefer_a/prefer_b/scope_both resolve the conflict;
// escalate keeps it unresolved so confirmation stays blocked until an owner decides.
func (s *RelateStore) ResolveContradiction(ctx context.Context, conflictID, resolution, note, by string) (map[string]any, error) {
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
SET r.status = $status, r.resolution = $resolution, r.resolved_at = $now, r.resolution_note = $note, r.resolved_by = $by`,
			map[string]any{"a": a, "b": b, "status": status, "resolution": resolution, "now": now, "note": note, "by": by}); err != nil {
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
	return map[string]any{"conflict_id": conflictID, "resolution": resolution, "status": status, "resolved_at": now, "resolved_by": by}, nil
}
