package authz

import (
	"reflect"
	"testing"
)

func TestPresets(t *testing.T) {
	admin := Effective(PresetCapabilities(PresetAdmin), nil, "")
	for _, c := range AllCapabilities {
		if !admin.Has(c) {
			t.Fatalf("admin must hold every capability, missing %s", c)
		}
	}
	mgr := Effective(PresetCapabilities(PresetManager), nil, "")
	for _, c := range []Capability{CapMembersManage, CapAPIKeys, CapAuditView} {
		if mgr.Has(c) {
			t.Fatalf("a manager must not hold %s", c)
		}
	}
	if !mgr.Has(CapSourcesManage) || !mgr.Has(CapKnowledgeExplore) || !mgr.Console() {
		t.Fatal("a manager uses the console and manages sources")
	}
	w := Effective(PresetCapabilities(PresetWorker), nil, "")
	if !reflect.DeepEqual(w.List(), []Capability{CapAsk, CapWorkOrders, CapOwnHistory}) {
		t.Fatalf("worker preset = %v", w.List())
	}
	if w.Console() {
		t.Fatal("a worker uses the voice app only")
	}
	if PresetCapabilities("nope") != nil {
		t.Fatal("an unknown preset grants nothing")
	}
}

func TestLegacyRoles(t *testing.T) {
	cases := map[string][]Capability{
		"admin":    AllCapabilities,
		"operator": {CapAsk, CapWorkOrders, CapOwnHistory},
		"viewer":   {CapAsk, CapOwnHistory},
		"":         {},
		"root":     {},
	}
	for role, want := range cases {
		got := Effective(LegacyRoleCapabilities(role), nil, "").List()
		if len(want) == 0 && len(got) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: got %v want %v", role, got, want)
		}
	}
	// An operator used to be able to ingest on the default graph. That is now an explicit capability.
	if Effective(LegacyRoleCapabilities("operator"), nil, "").Has(CapSourcesManage) {
		t.Fatal("operator must not manage sources unless granted")
	}
}

func TestEffectiveOverrides(t *testing.T) {
	worker := PresetCapabilities(PresetWorker)
	cases := []struct {
		name  string
		ovr   []Override
		graph string
		has   []Capability
		lacks []Capability
	}{
		{"no overrides", nil, "g1", []Capability{CapAsk, CapWorkOrders}, []Capability{CapSourcesManage}},
		{"remove work orders everywhere", []Override{{Capability: CapWorkOrders}}, "", nil, []Capability{CapWorkOrders}},
		{"grant sources everywhere", []Override{{Capability: CapSourcesManage, Granted: true}}, "g1", []Capability{CapSourcesManage}, nil},
		{"grant sources in one graph only", []Override{{Capability: CapSourcesManage, Granted: true, GraphID: "g1"}}, "g2", nil, []Capability{CapSourcesManage}},
		{"the graph override applies in that graph", []Override{{Capability: CapSourcesManage, Granted: true, GraphID: "g1"}}, "g1", []Capability{CapSourcesManage}, nil},
		{"graph override beats a global one", []Override{
			{Capability: CapWorkOrders, Granted: true},
			{Capability: CapWorkOrders, GraphID: "g1"},
		}, "g1", nil, []Capability{CapWorkOrders}},
		{"a graph override is not used outside a graph", []Override{{Capability: CapWorkOrders, GraphID: "g1"}}, "", []Capability{CapWorkOrders}, nil},
		{"unknown capability is ignored", []Override{{Capability: "root", Granted: true}}, "", nil, []Capability{"root"}},
	}
	for _, tc := range cases {
		s := Effective(worker, tc.ovr, tc.graph)
		for _, c := range tc.has {
			if !s.Has(c) {
				t.Errorf("%s: want %s", tc.name, c)
			}
		}
		for _, c := range tc.lacks {
			if s.Has(c) {
				t.Errorf("%s: must not have %s", tc.name, c)
			}
		}
	}
	// A role cannot smuggle in an unknown capability either.
	if Effective([]Capability{"superuser"}, nil, "").Has("superuser") {
		t.Fatal("unknown role capability must be dropped")
	}
}

func TestParseCapabilities(t *testing.T) {
	got := ParseCapabilities([]string{" ask ", "ask", "root", "work_orders"})
	if !reflect.DeepEqual(got, []Capability{CapAsk, CapWorkOrders}) {
		t.Fatalf("got %v", got)
	}
}

// Every route the gateway registers (services/gateway/cmd/gateway/main.go) must be in the table: an unknown route is
// refused, so forgetting one would break it, and putting it in the wrong row would open it. Keep this list in step
// with the gateway; the gateway has its own test that checks the two agree.
func TestRouteRequirements(t *testing.T) {
	cases := []struct {
		method, path string
		req          Requirement
		cap          Capability
	}{
		{"GET", "/healthz", ReqPublic, ""},
		{"POST", "/api/auth/login", ReqPublic, ""},
		{"POST", "/api/auth/register", ReqPublic, ""},
		{"GET", "/api/auth/me", ReqSignedIn, ""},
		{"GET", "/v1/auth/capabilities", ReqSignedIn, ""},
		{"POST", "/v1/auth/oauth/google/start", ReqCapability, CapSourcesManage},
		{"GET", "/v1/auth/oauth/refs", ReqCapability, CapSourcesManage},
		{"GET", "/v1/me/memory", ReqCapability, CapAsk},
		{"DELETE", "/api/me/memory/abc", ReqCapability, CapAsk},

		{"GET", "/api/graphs", ReqSignedIn, ""},
		{"GET", "/v1/graphs/g0123456789ab", ReqSignedIn, ""},
		{"GET", "/v1/graphs/g0123456789ab/access", ReqSignedIn, ""},
		{"POST", "/api/graphs", ReqCapability, CapGraphsManage},
		{"DELETE", "/api/graphs/g0123456789ab", ReqCapability, CapGraphsManage},
		{"GET", "/api/graphs/g0123456789ab/members", ReqCapability, CapGraphsManage},
		{"PUT", "/api/graphs/g0123456789ab/members/u1", ReqCapability, CapGraphsManage},

		{"GET", "/api/agents", ReqCapability, CapAsk},
		{"GET", "/v1/agents/a1/policy", ReqCapability, CapAsk},
		{"POST", "/api/agents", ReqCapability, CapAgentsManage},
		{"PUT", "/api/agents/a1", ReqCapability, CapAgentsManage},
		{"POST", "/api/agents/a1/publish", ReqCapability, CapAgentsManage},
		{"DELETE", "/api/agents/a1", ReqCapability, CapAgentsManage},
		{"GET", "/api/agent-runs", ReqCapability, CapActivityView},
		{"GET", "/api/agent-runs/export", ReqCapability, CapRunsExport},
		{"GET", "/api/audit-events", ReqCapability, CapAuditView},
		{"GET", "/api/audit-events/export", ReqCapability, CapAuditView},
		{"GET", "/api/api-clients", ReqCapability, CapAPIKeys},
		{"POST", "/v1/api-clients", ReqCapability, CapAPIKeys},
		{"GET", "/v1/admin/users", ReqCapability, CapMembersManage},
		{"POST", "/v1/admin/invites", ReqCapability, CapMembersManage},
		{"PUT", "/v1/admin/roles/r1", ReqCapability, CapMembersManage},
		{"GET", "/v1/admin/ingest-jobs", ReqCapability, CapSourcesManage},
		{"POST", "/v1/admin/dead-letters/1/requeue", ReqCapability, CapSourcesManage},

		{"POST", "/api/search", ReqCapability, CapAsk},
		{"POST", "/api/search/prefetch", ReqCapability, CapAsk},
		{"GET", "/api/schema", ReqCapability, CapAsk},
		{"GET", "/api/inventory/SEAL-DV-22", ReqCapability, CapAsk},
		{"POST", "/api/turn", ReqCapability, CapAsk},
		{"POST", "/v1/turn", ReqCapability, CapAsk},
		{"POST", "/v1/voice/turn", ReqCapability, CapAsk},
		{"POST", "/api/llm/intent", ReqCapability, CapAsk},
		{"GET", "/api/live/ws", ReqCapability, CapAsk},
		{"GET", "/api/live/status", ReqCapability, CapAsk},

		{"GET", "/api/lineage", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/graph/neighborhood", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/graph/overview", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/graph/relationships/summary", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/store/stats", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/claims/contradictions", ReqCapability, CapConflictsReview},
		{"POST", "/api/claims/conflicts/resolve", ReqCapability, CapConflictsReview},

		{"POST", "/v1/seed", ReqCapability, CapSourcesManage},
		{"POST", "/v1/ingest/batch", ReqCapability, CapSourcesManage},
		{"POST", "/v1/fixes", ReqCapability, CapSourcesManage},
		{"POST", "/v1/workers/run", ReqCapability, CapSourcesManage},
		{"GET", "/api/agents/a1/versions", ReqCapability, CapAgentsManage},
		{"GET", "/api/workflows", ReqCapability, CapAgentsManage},
		{"POST", "/api/workflows", ReqCapability, CapAgentsManage},
		{"PUT", "/v1/workflows/w1", ReqCapability, CapAgentsManage},
		{"GET", "/v1/workflows/w1/runs", ReqCapability, CapAgentsManage},
		{"POST", "/v1/voice/workflows/w1/run", ReqCapability, CapAgentsManage},
		{"POST", "/api/voice/workflows/w1/run", ReqCapability, CapAgentsManage},
		{"POST", "/v1/voice/turn", ReqCapability, CapAsk},
		{"GET", "/v1/agents/a1/versions", ReqCapability, CapAgentsManage},
		{"GET", "/api/semantics", ReqCapability, CapKnowledgeExplore},
		{"POST", "/api/semantics", ReqCapability, CapSourcesManage},
		{"GET", "/v1/semantics", ReqCapability, CapKnowledgeExplore},
		{"GET", "/api/connectors", ReqCapability, CapSourcesManage},
		{"POST", "/api/connectors", ReqCapability, CapSourcesManage},
		{"POST", "/api/connectors/c1/sync", ReqCapability, CapSourcesManage},
		{"POST", "/v1/connectors/documents", ReqCapability, CapSourcesManage},
		{"POST", "/v1/mcp/ingest", ReqCapability, CapSourcesManage},

		{"GET", "/api/actions/proposals", ReqCapability, CapOwnHistory},
		{"GET", "/v1/actions/proposals/p1", ReqCapability, CapOwnHistory},
		{"POST", "/api/actions/propose", ReqCapability, CapWorkOrders},
		{"POST", "/v1/actions/proposals/p1/reconcile", ReqCapability, CapWorkOrders},
		{"POST", "/api/work-orders", ReqCapability, CapWorkOrders},
		{"GET", "/v1/work-orders", ReqCapability, CapOwnHistory},

		{"POST", "/v1/public/search", ReqOtherGate, ""},
		{"POST", "/v1/webhooks/jira/c1", ReqOtherGate, ""},
		{"POST", "/v1/integrations/slack/events", ReqOtherGate, ""},

		{"GET", "/v1/nothing-here", ReqUnknown, ""},
		{"POST", "/v1/searchx", ReqUnknown, ""},
		{"GET", "/v1/seedling", ReqUnknown, ""},
	}
	for _, tc := range cases {
		req, cp := RouteRequirement(tc.method, tc.path)
		if req != tc.req || cp != tc.cap {
			t.Errorf("%s %s: got (%d, %q) want (%d, %q)", tc.method, tc.path, req, cp, tc.req, tc.cap)
		}
	}
}

func TestOrgRoleFor(t *testing.T) {
	cases := []struct {
		caps []Capability
		want string
	}{
		{PresetCapabilities(PresetAdmin), "admin"},
		{PresetCapabilities(PresetManager), "admin"},
		{PresetCapabilities(PresetWorker), "operator"},
		{[]Capability{CapAsk, CapSourcesManage}, "operator"},
		{[]Capability{CapAsk, CapOwnHistory}, "viewer"},
		{nil, ""},
	}
	for _, tc := range cases {
		if got := OrgRoleFor(Effective(tc.caps, nil, "")); got != tc.want {
			t.Errorf("%v: got %q want %q", tc.caps, got, tc.want)
		}
	}
}
