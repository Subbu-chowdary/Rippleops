package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
)

// Agent evals: a named set of questions for one agent definition, with what must and must not happen.
// They run against fake backends in text mode, so they are deterministic and fast enough for CI. They prove an
// agent's permissions and guardrails hold when its definition changes. They do NOT measure answer quality or
// the language model; that needs a model and a labelled set, and is not claimed here.
//
// Add a file to testdata/evals to cover a new agent definition.
type evalFile struct {
	Agent struct {
		Name  string   `json:"name"`
		Tools []string `json:"tools"`
	} `json:"agent"`
	Cases []evalCase `json:"cases"`
}

type evalCase struct {
	Name       string `json:"name"`
	Text       string `json:"text"`
	Confirm    bool   `json:"confirm"`
	ProposalID string `json:"proposal_id"`
	Expect     struct {
		Refused    bool           `json:"refused"`
		Contains   []string       `json:"contains"`
		NotContain []string       `json:"not_contains"`
		Calls      map[string]int `json:"calls"`
		CallsTotal *int           `json:"calls_total"`
	} `json:"expect"`
}

func TestAgentEvals(t *testing.T) {
	files, err := filepath.Glob("testdata/evals/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no eval sets found: %v", err)
	}
	cases := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var set evalFile
		if err := json.Unmarshal(raw, &set); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, c := range set.Cases {
			cases++
			t.Run(strings.TrimSuffix(filepath.Base(f), ".json")+"/"+c.Name, func(t *testing.T) {
				r, calls, stop := policyBackend(t)
				defer stop()
				p := &agentpolicy.Policy{AgentID: "eval", Name: set.Agent.Name, Tools: set.Agent.Tools}
				out, _ := r.Handle(TurnRequest{Text: c.Text, Confirm: c.Confirm, ProposalID: c.ProposalID, Language: "en-IN", OrgID: "org-a", StoreKey: "org-a", Policy: p})
				if out.Refused != c.Expect.Refused {
					t.Errorf("refused = %v, want %v (said %q)", out.Refused, c.Expect.Refused, out.SpokenText)
				}
				for _, s := range c.Expect.Contains {
					if !strings.Contains(out.SpokenText, s) {
						t.Errorf("answer %q should contain %q", out.SpokenText, s)
					}
				}
				for _, s := range c.Expect.NotContain {
					if strings.Contains(out.SpokenText, s) {
						t.Errorf("answer %q must not contain %q", out.SpokenText, s)
					}
				}
				for name, want := range c.Expect.Calls {
					ctr, ok := calls[name]
					if !ok {
						t.Fatalf("unknown backend %q in eval", name)
					}
					if got := int(ctr.Load()); got != want {
						t.Errorf("%s calls = %d, want %d", name, got, want)
					}
				}
				if c.Expect.CallsTotal != nil {
					if got := int(total(calls)); got != *c.Expect.CallsTotal {
						t.Errorf("total backend calls = %d, want %d (%v)", got, *c.Expect.CallsTotal, calls)
					}
				}
			})
		}
	}
	if cases < 5 {
		t.Fatalf("only %d eval cases ran; the sets were not read", cases)
	}
}
