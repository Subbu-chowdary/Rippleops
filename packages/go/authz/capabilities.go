package authz

import (
	"sort"
	"strings"
)

// Capability is one thing a person may do in RippleOps. Roles are named sets of capabilities that an organisation's
// admin defines; the admin can also grant or remove single capabilities for one person, everywhere or in one graph.
// What a person may do is decided here and nowhere else: the gateway enforces RouteRequirement, the auth service
// checks the same capabilities for its own routes, and the web app only reflects them.
type Capability string

const (
	CapAsk              Capability = "ask"               // ask by voice or text, personal memory
	CapWorkOrders       Capability = "work_orders"       // propose and confirm work orders (still propose, read back, confirm)
	CapOwnHistory       Capability = "own_history"       // see one's own proposals and work orders
	CapActivityView     Capability = "activity_view"     // see the organisation's activity: everyone's proposals and agent runs
	CapConflictsReview  Capability = "conflicts_review"  // see and settle contradictions between sources
	CapKnowledgeExplore Capability = "knowledge_explore" // browse the graph, lineage, relationships and types
	CapSourcesManage    Capability = "sources_manage"    // connectors, pushing documents, ingest runs, OAuth sign-in to sources
	CapAgentsManage     Capability = "agents_manage"     // create, edit, publish and delete agents
	CapRunsExport       Capability = "runs_export"       // export run history
	CapGraphsManage     Capability = "graphs_manage"     // create and delete graphs, manage graph members
	CapMembersManage    Capability = "members_manage"    // people, roles, invites and every capability toggle
	CapAPIKeys          Capability = "api_keys"          // create and revoke API keys
	CapAuditView        Capability = "audit_view"        // read and export the audit trail
)

// AllCapabilities is every capability, in the order the admin screen lists them.
var AllCapabilities = []Capability{
	CapAsk, CapWorkOrders, CapOwnHistory,
	CapActivityView, CapConflictsReview, CapKnowledgeExplore, CapSourcesManage,
	CapAgentsManage, CapRunsExport, CapGraphsManage,
	CapMembersManage, CapAPIKeys, CapAuditView,
}

// consoleCapabilities are the ones that need the console. Someone with none of them uses the voice-only app.
var consoleCapabilities = []Capability{
	CapActivityView, CapConflictsReview, CapKnowledgeExplore, CapSourcesManage, CapAgentsManage,
	CapRunsExport, CapGraphsManage, CapMembersManage, CapAPIKeys, CapAuditView,
}

// Valid reports whether c is a known capability.
func (c Capability) Valid() bool {
	for _, k := range AllCapabilities {
		if c == k {
			return true
		}
	}
	return false
}

// Built-in role presets. An organisation starts with these three; its admin can add more.
const (
	PresetAdmin   = "admin"
	PresetManager = "manager"
	PresetWorker  = "worker"
)

// PresetCapabilities returns the capabilities of a built-in role. An unknown preset has none.
func PresetCapabilities(preset string) []Capability {
	switch preset {
	case PresetAdmin:
		return append([]Capability(nil), AllCapabilities...)
	case PresetManager:
		var out []Capability
		for _, c := range AllCapabilities {
			if c != CapMembersManage && c != CapAPIKeys && c != CapAuditView {
				out = append(out, c)
			}
		}
		return out
	case PresetWorker:
		return []Capability{CapAsk, CapWorkOrders, CapOwnHistory}
	}
	return nil
}

// LegacyRoleCapabilities maps the organisation roles that existed before roles were data, so tokens and rows written
// before the migration keep working: admin is an Admin, operator a Worker, viewer a Worker who cannot raise orders.
func LegacyRoleCapabilities(orgRole string) []Capability {
	switch orgRole {
	case "admin":
		return PresetCapabilities(PresetAdmin)
	case "operator":
		return PresetCapabilities(PresetWorker)
	case "viewer":
		return []Capability{CapAsk, CapOwnHistory}
	}
	return nil
}

// Override grants or removes one capability for one person. GraphID is empty for "everywhere".
type Override struct {
	Capability Capability `json:"capability"`
	Granted    bool       `json:"granted"`
	GraphID    string     `json:"graph_id,omitempty"`
}

// CapSet is a set of capabilities.
type CapSet map[Capability]bool

// Has reports whether the set holds c.
func (s CapSet) Has(c Capability) bool { return s[c] }

// Console reports whether the set needs the console, not just the voice app.
func (s CapSet) Console() bool {
	for _, c := range consoleCapabilities {
		if s[c] {
			return true
		}
	}
	return false
}

// List returns the set in a stable order.
func (s CapSet) List() []Capability {
	out := make([]Capability, 0, len(s))
	for _, c := range AllCapabilities {
		if s[c] {
			out = append(out, c)
		}
	}
	return out
}

// Effective is what one person may do in one graph: their role's capabilities, then their own overrides that apply
// everywhere, then their overrides for this graph (most specific wins). Unknown capabilities are ignored, so a bad row
// cannot grant something that does not exist. Pass graphID "" for capabilities outside any graph.
func Effective(role []Capability, overrides []Override, graphID string) CapSet {
	s := CapSet{}
	for _, c := range role {
		if c.Valid() {
			s[c] = true
		}
	}
	apply := func(o Override) {
		if !o.Capability.Valid() {
			return
		}
		if o.Granted {
			s[o.Capability] = true
		} else {
			delete(s, o.Capability)
		}
	}
	for _, o := range overrides {
		if o.GraphID == "" {
			apply(o)
		}
	}
	if graphID != "" {
		for _, o := range overrides {
			if o.GraphID == graphID {
				apply(o)
			}
		}
	}
	return s
}

// Requirement says what a request through the gateway needs.
type Requirement int

const (
	ReqUnknown    Requirement = iota // not in the table: refused, so a new route cannot be reachable by accident
	ReqPublic                        // no sign-in (health, sign-in, register)
	ReqSignedIn                      // any signed-in person; the upstream service decides the rest
	ReqCapability                    // the capability returned alongside
	ReqOtherGate                     // authenticated elsewhere (API keys, platform webhooks), not by a person's token
)

type routeRule struct {
	method string // "" for any method; "READ" for GET, HEAD and OPTIONS; "WRITE" for anything else
	prefix string // matched against the path with /api/ rewritten to /v1/
	exact  bool   // the path must equal prefix, not just start with it
	has    string // and the path must also contain this ("" for no condition)
	req    Requirement
	cap    Capability
}

// routeTable is ordered: the first rule that matches decides. Keep the more specific rules first.
var routeTable = []routeRule{
	{prefix: "/healthz", req: ReqPublic},
	{prefix: "/v1/auth/login", req: ReqPublic},
	{prefix: "/v1/auth/register", req: ReqPublic},
	{prefix: "/v1/auth/oauth/", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/auth/", req: ReqSignedIn},
	{prefix: "/v1/public/", req: ReqOtherGate},
	{prefix: "/v1/webhooks/", req: ReqOtherGate},
	{prefix: "/v1/integrations/", req: ReqOtherGate},

	{prefix: "/v1/me/", req: ReqCapability, cap: CapAsk},

	{method: "POST", prefix: "/v1/graphs", exact: true, req: ReqCapability, cap: CapGraphsManage},
	{prefix: "/v1/graphs/", has: "/members", req: ReqCapability, cap: CapGraphsManage},
	{method: "DELETE", prefix: "/v1/graphs/", req: ReqCapability, cap: CapGraphsManage},
	{method: "READ", prefix: "/v1/graphs", req: ReqSignedIn},

	{prefix: "/v1/agents", has: "/runs", req: ReqCapability, cap: CapActivityView},
	{prefix: "/v1/agents", has: "/versions", req: ReqCapability, cap: CapAgentsManage},
	{method: "READ", prefix: "/v1/agents", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/agents", req: ReqCapability, cap: CapAgentsManage},
	// Workflows: fixed plans that can only propose. Defining and running them is part of managing agents.
	{prefix: "/v1/workflows", req: ReqCapability, cap: CapAgentsManage},
	{prefix: "/v1/voice/workflows", req: ReqCapability, cap: CapAgentsManage},
	{prefix: "/v1/agent-runs/export", req: ReqCapability, cap: CapRunsExport},
	{prefix: "/v1/agent-runs", req: ReqCapability, cap: CapActivityView},
	{prefix: "/v1/audit-events", req: ReqCapability, cap: CapAuditView},
	{prefix: "/v1/api-clients", req: ReqCapability, cap: CapAPIKeys},
	{prefix: "/v1/admin/users", req: ReqCapability, cap: CapMembersManage},
	{prefix: "/v1/admin/invites", req: ReqCapability, cap: CapMembersManage},
	{prefix: "/v1/admin/roles", req: ReqCapability, cap: CapMembersManage},
	{prefix: "/v1/admin/", req: ReqCapability, cap: CapSourcesManage}, // ingest jobs, stages, dead letters

	{prefix: "/v1/search", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/schema", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/inventory/", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/turn", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/voice/", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/llm/", req: ReqCapability, cap: CapAsk},
	{prefix: "/v1/live/", req: ReqCapability, cap: CapAsk},

	{prefix: "/v1/lineage", req: ReqCapability, cap: CapKnowledgeExplore},
	{prefix: "/v1/graph/", req: ReqCapability, cap: CapKnowledgeExplore},
	{prefix: "/v1/store/", req: ReqCapability, cap: CapKnowledgeExplore},
	{prefix: "/v1/claims/", req: ReqCapability, cap: CapConflictsReview},

	{prefix: "/v1/seed", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/ingest/", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/fixes", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/workers/", req: ReqCapability, cap: CapSourcesManage},
	// Semantics (an organisation's own code prefixes and entity types): anyone who can explore knowledge may read
	// them, changing them is part of managing sources.
	{method: "READ", prefix: "/v1/semantics", req: ReqCapability, cap: CapKnowledgeExplore},
	{prefix: "/v1/semantics", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/connectors", req: ReqCapability, cap: CapSourcesManage},
	{prefix: "/v1/mcp/", req: ReqCapability, cap: CapSourcesManage},

	// Proposals and work orders: reading them is one's own history (the actions service limits the list to the
	// caller unless they hold activity_view); creating, confirming or reconciling them needs work_orders.
	{method: "READ", prefix: "/v1/actions/", req: ReqCapability, cap: CapOwnHistory},
	{method: "READ", prefix: "/v1/work-orders", req: ReqCapability, cap: CapOwnHistory},
	{prefix: "/v1/actions/", req: ReqCapability, cap: CapWorkOrders},
	{prefix: "/v1/work-orders", req: ReqCapability, cap: CapWorkOrders},
}

// RouteRequirement returns what a request needs. Paths are compared after /api/ is rewritten to /v1/, because the
// console's /api routes are aliases of the same upstream routes.
func RouteRequirement(method, path string) (Requirement, Capability) {
	p := path
	if strings.HasPrefix(p, "/api/") {
		p = "/v1/" + strings.TrimPrefix(p, "/api/")
	}
	read := method == "GET" || method == "HEAD" || method == "OPTIONS"
	for _, r := range routeTable {
		switch r.method {
		case "":
		case "READ":
			if !read {
				continue
			}
		case "WRITE":
			if read {
				continue
			}
		default:
			if method != r.method {
				continue
			}
		}
		if r.exact {
			if p != r.prefix {
				continue
			}
		} else if base := strings.TrimSuffix(r.prefix, "/"); p != base && !strings.HasPrefix(p, base+"/") {
			continue // a segment match: /v1/search covers /v1/search and /v1/search/prefetch, never /v1/searchx
		}
		if r.has != "" && !strings.Contains(p, r.has) {
			continue
		}
		return r.req, r.cap
	}
	return ReqUnknown, ""
}

// ParseCapabilities turns stored strings into capabilities, dropping unknown ones, sorted and without duplicates.
func ParseCapabilities(in []string) []Capability {
	seen := map[Capability]bool{}
	for _, v := range in {
		c := Capability(strings.TrimSpace(v))
		if c.Valid() {
			seen[c] = true
		}
	}
	out := make([]Capability, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// OrgRoleFor is the organisation-level role that GraphAccess understands, derived from capabilities, so graph
// membership rules stay in GraphAccess and are not re-implemented: managing graphs makes you admin of every graph,
// raising work orders or managing sources lets you write the default graph, anything else reads.
func OrgRoleFor(s CapSet) string {
	switch {
	case s.Has(CapGraphsManage):
		return "admin"
	case s.Has(CapSourcesManage), s.Has(CapWorkOrders):
		return "operator"
	case len(s) > 0:
		return "viewer"
	}
	return ""
}
