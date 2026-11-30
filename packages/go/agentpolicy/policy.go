// Package agentpolicy holds the rules for what an agent may do, shared by the auth service (which stores agent
// definitions and validates them) and the voice service (which enforces them while an agent is talking).
package agentpolicy

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rippleops/rippleops/packages/go/authz"
)

// Tool ids. They are the same names the Live model sees, so one allow list governs typed and spoken turns.
const (
	ToolSearch     = "search_knowledge"
	ToolInventory  = "check_inventory"
	ToolPropose    = "propose_action" // create a work order proposal; confirming it is part of the same permission
	ToolCaptureFix = "capture_fix"    // teach the graph a fix
)

type ToolInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Writes      bool   `json:"writes"` // changes the graph or another system
}

// Tools lists every tool an agent can be given, in the order the builder shows them.
func Tools() []ToolInfo {
	return []ToolInfo{
		{ToolSearch, "Search knowledge", "Answer from the graph with cited sources.", false},
		{ToolInventory, "Check stock", "Look up a part's quantity and bin.", false},
		{ToolPropose, "Create work orders", "Propose a work order. It is only created after the person confirms.", true},
		{ToolCaptureFix, "Learn fixes", "Save a fix a technician describes into the graph.", true},
	}
}

func ValidTool(id string) bool {
	for _, t := range Tools() {
		if t.ID == id {
			return true
		}
	}
	return false
}

// ToolForIntent says which tool a typed turn's intent needs. Intents that need no tool return false.
// Confirming a work order needs the same permission as proposing one.
func ToolForIntent(intent string) (string, bool) {
	switch intent {
	case "search_knowledge":
		return ToolSearch, true
	case "check_inventory":
		return ToolInventory, true
	case "propose_work_order", "confirm_action":
		return ToolPropose, true
	case "capture_fix":
		return ToolCaptureFix, true
	}
	return "", false
}

// Policy is what the voice service enforces for one conversation. A nil *Policy is the default assistant: everything allowed.
type Policy struct {
	AgentID      string   `json:"agent_id"`
	Name         string   `json:"name"`
	Instructions string   `json:"instructions"`
	Tools        []string `json:"tools"`
	TextModel    string   `json:"text_model,omitempty"`
	LiveModel    string   `json:"live_model,omitempty"`
	GraphID      string   `json:"graph_id,omitempty"`
	StoreKey     string   `json:"store_key,omitempty"` // the store this agent works on; a request for another store is refused
}

// Allows reports whether the agent may use a tool. It is safe on a nil receiver.
func (p *Policy) Allows(tool string) bool {
	if p == nil {
		return true
	}
	for _, t := range p.Tools {
		if t == tool {
			return true
		}
	}
	return false
}

// ReadOnly returns a policy that can only read: the tools that change data (proposing work orders, capturing fixes)
// are removed. A nil policy becomes the default assistant restricted to reading. It never widens anything.
func ReadOnly(p *Policy) *Policy {
	out := &Policy{Name: "Read-only access"}
	if p != nil {
		cp := *p
		out = &cp
	}
	out.Tools = nil
	if p == nil {
		out.Tools = []string{ToolSearch, ToolInventory}
	} else {
		for _, t := range p.Tools {
			if t == ToolSearch || t == ToolInventory {
				out.Tools = append(out.Tools, t)
			}
		}
	}
	return out
}

// AllowedTools returns the allowed tools in a stable order; a nil policy allows all of them.
func (p *Policy) AllowedTools() []string {
	if p == nil {
		var all []string
		for _, t := range Tools() {
			all = append(all, t.ID)
		}
		return all
	}
	out := append([]string{}, p.Tools...)
	sort.Strings(out)
	return out
}

// Refusal is what the agent says when asked for something it is not set up to do.
func Refusal(name, tool string) string {
	what := map[string]string{
		ToolSearch:     "answer questions from the knowledge graph",
		ToolInventory:  "check stock",
		ToolPropose:    "create work orders",
		ToolCaptureFix: "save new fixes",
	}[tool]
	if what == "" {
		what = "do that"
	}
	if name == "" {
		name = "This agent"
	}
	return fmt.Sprintf("%s is not set up to %s. Use another agent, or ask an administrator to change this one.", name, what)
}

type Input struct {
	Name         string
	Description  string
	Instructions string
	Tools        []string
	TextModel    string
	LiveModel    string
	GraphID      string
}

var ErrInvalid = errors.New("invalid agent")

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Validate checks an agent definition. Model allow lists come from the environment; an empty model means "the service default".
func Validate(in Input, allowedText, allowedLive []string) error {
	name := strings.TrimSpace(in.Name)
	if len(name) < 2 || len(name) > 60 {
		return bad("the name must be 2 to 60 characters")
	}
	if len(in.Description) > 200 {
		return bad("the description is limited to 200 characters")
	}
	if len(in.Instructions) > 4000 {
		return bad("the instructions are limited to 4000 characters")
	}
	if len(in.Tools) == 0 {
		return bad("choose at least one tool")
	}
	seen := map[string]bool{}
	for _, t := range in.Tools {
		if !ValidTool(t) {
			return bad("unknown tool %q", t)
		}
		if seen[t] {
			return bad("tool %q is listed twice", t)
		}
		seen[t] = true
	}
	if !authz.ValidGraphID(in.GraphID) {
		return bad("unknown graph")
	}
	if in.TextModel != "" && !contains(allowedText, in.TextModel) {
		return bad("model %q is not available for text", in.TextModel)
	}
	if in.LiveModel != "" && !contains(allowedLive, in.LiveModel) {
		return bad("model %q is not available for voice", in.LiveModel)
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// ParseList reads a comma separated environment value.
func ParseList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
