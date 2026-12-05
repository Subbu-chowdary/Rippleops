// Package exec is the Exec Factory — typed tools for propose/confirm (and future MCP).
// Ripple Safe gates callers; Ripple Trace records propose/confirm events.
package exec

import (
	"sync"

	"github.com/rippleops/rippleops/packages/go/trace"
)

const (
	ToolProposeWO  = "propose_work_order"
	ToolConfirmWO  = "confirm_work_order"
	ToolCaptureFix = "capture_fix"
)

// Tool describes one Exec Factory capability (no free Cypher).
type Tool struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"` // mutate|read
	Description string `json:"description"`
	ConfirmGate bool   `json:"confirm_gate"`
}

// Factory is the tool registry + Trace ring for actions.
type Factory struct {
	mu    sync.RWMutex
	tools map[string]Tool
	Trace *trace.Ring
}

func New(traceRing *trace.Ring) *Factory {
	f := &Factory{
		tools: map[string]Tool{},
		Trace: traceRing,
	}
	f.Register(Tool{
		Name: ToolProposeWO, Kind: "mutate", ConfirmGate: false,
		Description: "Stage a work order proposal for spoken confirm",
	})
	f.Register(Tool{
		Name: ToolConfirmWO, Kind: "mutate", ConfirmGate: true,
		Description: "Confirm a proposal and write WO to graph",
	})
	f.Register(Tool{
		Name: ToolCaptureFix, Kind: "mutate", ConfirmGate: false,
		Description: "Capture a technician fix into the graph",
	})
	return f
}

func (f *Factory) Register(t Tool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tools[t.Name] = t
}

func (f *Factory) List() []Tool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]Tool, 0, len(f.tools))
	for _, t := range f.tools {
		out = append(out, t)
	}
	return out
}

func (f *Factory) Has(name string) bool {
	f.mu.RLock()
	defer f.mu.RUnlock()
	_, ok := f.tools[name]
	return ok
}

func (f *Factory) Record(kind, orgID, proposalID, tool string, detail map[string]any) {
	if f == nil || f.Trace == nil {
		return
	}
	f.Trace.Record(trace.Event{
		ID:         kind + "-" + proposalID,
		Kind:       kind,
		OrgID:      orgID,
		ProposalID: proposalID,
		Tool:       tool,
		Detail:     detail,
	})
}
