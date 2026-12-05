// Package trace is Ripple Trace — the evidence / decision / confirm rail.
// Retrieval decisions and confirm-gated writes leave an inspectable event trail.
package trace

import (
	"sync"
	"time"
)

// Decision explains why a retrieval result was selected (Ripple Trace on Context Loader).
type Decision struct {
	TraceID     string             `json:"trace_id,omitempty"`
	OrgID       string             `json:"org_id,omitempty"`
	WhySelected []string           `json:"why_selected,omitempty"`
	Filters     []string           `json:"filters,omitempty"`
	Ranker      string             `json:"ranker,omitempty"`
	CacheHit    bool               `json:"cache_hit,omitempty"`
	Scores      map[string]float64 `json:"scores,omitempty"`
	At          time.Time          `json:"at,omitempty"`
}

// Event is one durable-ish audit step (confirm, propose, refuse).
type Event struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"` // propose|confirm|refuse|retrieve
	OrgID      string         `json:"org_id,omitempty"`
	UserID     string         `json:"user_id,omitempty"`
	ProposalID string         `json:"proposal_id,omitempty"`
	Tool       string         `json:"tool,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
	At         time.Time      `json:"at"`
}

// Ring is a bounded in-process event log (per-service Trace rail).
type Ring struct {
	mu   sync.Mutex
	max  int
	data []Event
}

func NewRing(max int) *Ring {
	if max <= 0 {
		max = 256
	}
	return &Ring{max: max, data: make([]Event, 0, max)}
}

func (r *Ring) Record(e Event) {
	if r == nil {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.data = append(r.data, e)
	if len(r.data) > r.max {
		r.data = r.data[len(r.data)-r.max:]
	}
}

func (r *Ring) Recent(n int) []Event {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 || n > len(r.data) {
		n = len(r.data)
	}
	out := make([]Event, n)
	copy(out, r.data[len(r.data)-n:])
	return out
}

func (r *Ring) Len() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.data)
}

// RetrievalDecision builds a Context Loader decision for an EvidenceBundle response.
func RetrievalDecision(orgID, ranker string, cacheHit bool, chunkIDs []string, filters ...string) Decision {
	why := make([]string, 0, len(chunkIDs))
	for _, id := range chunkIDs {
		if id != "" {
			why = append(why, "chunk:"+id)
		}
	}
	return Decision{
		OrgID:       orgID,
		Ranker:      ranker,
		CacheHit:    cacheHit,
		WhySelected: why,
		Filters:     filters,
		At:          time.Now().UTC(),
	}
}
