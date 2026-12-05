package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type call struct {
	tool string
	args map[string]any
}

// fakeTools records every call and answers from a table, so a test can prove what was and was not called.
type fakeTools struct {
	calls []call
	reply map[string]map[string]any
	err   error
	slow  bool
}

func (f *fakeTools) Call(ctx context.Context, tool string, args map[string]any) (map[string]any, error) {
	f.calls = append(f.calls, call{tool, args})
	if f.slow {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.reply[tool], nil
}

func restock() Definition {
	return Definition{
		Inputs: []Input{{Name: "part", Label: "Part code", Required: true}, {Name: "machine", Label: "Machine", Required: true}},
		Steps: []Step{
			{ID: "stock", Type: StepStock, Params: map[string]string{"part_code": "{{input.part}}"}},
			{ID: "enough", Type: StepStopUnless, Unless: &Condition{Ref: "steps.stock.qty", Op: "lt", Value: "2"}, Message: "{{steps.stock.qty}} of {{input.part}} in {{steps.stock.bin}}: enough"},
			{ID: "order", Type: StepPropose, Params: map[string]string{"machine_code": "{{input.machine}}", "assignee": "Ravi", "due": "today", "description": "Reorder {{input.part}}"}},
			{ID: "done", Type: StepResult, Message: "Proposed {{steps.order.proposal_id}}. A person confirms it in Activity."},
		},
	}
}

// copyOf returns a definition that can be changed without touching the original.
func copyOf(d Definition) Definition {
	out := Definition{Inputs: append([]Input(nil), d.Inputs...), Steps: append([]Step(nil), d.Steps...)}
	for i := range out.Steps {
		p := map[string]string{}
		for k, v := range out.Steps[i].Params {
			p[k] = v
		}
		out.Steps[i].Params = p
		if out.Steps[i].Unless != nil {
			u := *out.Steps[i].Unless
			out.Steps[i].Unless = &u
		}
	}
	return out
}

func TestValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Definition)
		want   string // part of the error; "" means valid
	}{
		{"a good workflow", func(d *Definition) {}, ""},
		{"no steps", func(d *Definition) { d.Steps = nil }, "at least one step"},
		{"too many steps", func(d *Definition) {
			d.Steps = nil
			for i := 0; i < MaxSteps+1; i++ {
				d.Steps = append(d.Steps, Step{ID: "s" + string(rune('a'+i)), Type: StepResult})
			}
		}, "at most"},
		{"an unknown step type", func(d *Definition) { d.Steps[0].Type = "email" }, "not a step"},
		{"a step that confirms", func(d *Definition) { d.Steps[2].Type = "confirm_and_execute" }, "not a step"},
		{"confirm named as a step", func(d *Definition) { d.Steps = append(d.Steps, Step{ID: "go", Type: "confirm"}) }, "not a step"},
		{"a reference to a later step", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{steps.order.proposal_id}}" }, "comes earlier"},
		{"a reference to itself", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{steps.stock.qty}}" }, "comes earlier"},
		{"a field the step does not give", func(d *Definition) { d.Steps[1].Unless.Ref = "steps.stock.colour" }, "does not provide"},
		{"an undeclared input", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{input.nope}}" }, "no input called"},
		{"an expression instead of a reference", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{ 1 + 1 }}" }, "not a reference"},
		{"a reference to something else", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{secrets.x}}" }, "not something a step can use"},
		{"an unclosed brace", func(d *Definition) { d.Steps[0].Params["part_code"] = "{{input.part" }, "not closed"},
		{"a parameter the step does not take", func(d *Definition) { d.Steps[0].Params["shell"] = "rm -rf" }, "does not take"},
		{"a missing parameter", func(d *Definition) { delete(d.Steps[0].Params, "part_code") }, "needs"},
		{"the same id twice", func(d *Definition) { d.Steps[3].ID = "stock" }, "used twice"},
		{"a bad id", func(d *Definition) { d.Steps[0].ID = "Stock!" }, "id must be"},
		{"a bad comparison", func(d *Definition) { d.Steps[1].Unless.Op = "contains" }, "comparison"},
		{"stop_unless without a condition", func(d *Definition) { d.Steps[1].Unless = nil }, "needs a condition"},
		{"a condition on another step", func(d *Definition) { d.Steps[0].Unless = &Condition{Ref: "input.part", Op: "eq", Value: "x"} }, "only stop_unless"},
		{"a very long parameter", func(d *Definition) { d.Steps[0].Params["part_code"] = strings.Repeat("x", MaxParamLength+1) }, "too long"},
		{"the same input twice", func(d *Definition) { d.Inputs = append(d.Inputs, Input{Name: "part"}) }, "twice"},
	}
	for _, c := range cases {
		d := copyOf(restock())
		c.mutate(&d)
		err := Validate(d)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpectedly refused: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: want an error with %q, got %v", c.name, c.want, err)
		}
	}
}

func TestARunThatProposesNeverConfirms(t *testing.T) {
	tools := &fakeTools{reply: map[string]map[string]any{
		ToolStock:   {"part_code": "SEAL-DV-22", "qty": float64(1), "bin": "B-14"},
		ToolPropose: {"proposal_id": "p-77", "read_back": "Reorder SEAL-DV-22 on LINE3-COMP", "blocked": false},
	}}
	res := Run(context.Background(), restock(), map[string]string{"part": "SEAL-DV-22", "machine": "LINE3-COMP"}, tools, Options{CanPropose: true})
	if res.Status != "completed" || len(res.Proposals) != 1 || res.Proposals[0] != "p-77" {
		t.Fatalf("run: %+v", res)
	}
	var names []string
	for _, c := range tools.calls {
		names = append(names, c.tool)
		if strings.Contains(c.tool, "confirm") {
			t.Fatalf("a workflow must never confirm: called %s", c.tool)
		}
	}
	if strings.Join(names, ",") != ToolStock+","+ToolPropose {
		t.Fatalf("calls: %v", names)
	}
	if tools.calls[1].args["description"] != "Reorder SEAL-DV-22" {
		t.Fatalf("references are filled in: %v", tools.calls[1].args)
	}
	if !strings.Contains(res.Message, "Proposed p-77") {
		t.Fatalf("message: %q", res.Message)
	}
	last := res.Steps[len(res.Steps)-1]
	if res.Steps[0].Output["qty"] != "1" || res.Steps[0].Status != "completed" || last.Type != StepResult {
		t.Fatalf("trace: %+v", res.Steps)
	}
}

func TestEnoughStockStopsTheRunBeforeAnythingIsProposed(t *testing.T) {
	tools := &fakeTools{reply: map[string]map[string]any{ToolStock: {"part_code": "SEAL-DV-22", "qty": float64(5), "bin": "B-14"}}}
	res := Run(context.Background(), restock(), map[string]string{"part": "SEAL-DV-22", "machine": "LINE3-COMP"}, tools, Options{CanPropose: true})
	if res.Status != "stopped" || !strings.Contains(res.Message, "5 of SEAL-DV-22 in B-14") {
		t.Fatalf("run: %+v", res)
	}
	if len(tools.calls) != 1 || len(res.Proposals) != 0 {
		t.Fatalf("only the stock lookup may happen: %v", tools.calls)
	}
}

func TestAStepThatCannotBeRunMakesNoCall(t *testing.T) {
	// A definition that skipped validation (or was edited in storage) is still refused by the runner.
	for _, typ := range []string{"confirm_and_execute", "confirm_action", "confirm", "capture_fix", "shell"} {
		tools := &fakeTools{}
		d := Definition{Steps: []Step{{ID: "x", Type: typ, Params: map[string]string{"proposal_id": "p1"}}}}
		res := Run(context.Background(), d, nil, tools, Options{CanPropose: true})
		if res.Status != "failed" || len(tools.calls) != 0 {
			t.Errorf("%s: status %s, %d calls (want failed, none)", typ, res.Status, len(tools.calls))
		}
	}
	if allowedTool("confirm_and_execute") || allowedTool("capture_fix") || !allowedTool(ToolPropose) {
		t.Fatal("the runner's tool list must be search, stock and propose only")
	}
}

func TestProposingNeedsThePermissionAndMakesNoCallWithout(t *testing.T) {
	tools := &fakeTools{reply: map[string]map[string]any{ToolStock: {"qty": float64(0)}}}
	res := Run(context.Background(), restock(), map[string]string{"part": "P", "machine": "M"}, tools, Options{CanPropose: false})
	if res.Status != "failed" || !strings.Contains(res.Message, "permission") {
		t.Fatalf("run: %+v", res)
	}
	for _, c := range tools.calls {
		if c.tool == ToolPropose {
			t.Fatal("a caller without the work-order permission must not reach the propose tool")
		}
	}
}

func TestAMissingOrFailedLookupNeverCountsAsEnoughStock(t *testing.T) {
	// No quantity came back: an ordering comparison is never satisfied, so the run stops rather than guessing.
	tools := &fakeTools{reply: map[string]map[string]any{ToolStock: {"part_code": "P"}}}
	res := Run(context.Background(), restock(), map[string]string{"part": "P", "machine": "M"}, tools, Options{CanPropose: true})
	if res.Status != "stopped" {
		t.Fatalf("a missing quantity should stop the run: %+v", res)
	}
	// A tool error fails the step and ends the run; nothing later runs.
	tools = &fakeTools{err: errors.New("graph unavailable")}
	res = Run(context.Background(), restock(), map[string]string{"part": "P", "machine": "M"}, tools, Options{CanPropose: true})
	if res.Status != "failed" || len(res.Steps) != 1 || res.Steps[0].Status != "failed" || len(tools.calls) != 1 {
		t.Fatalf("run: %+v", res)
	}
	// A tool that answers with an error field is a failure too.
	tools = &fakeTools{reply: map[string]map[string]any{ToolStock: {"error": "part_code is required"}}}
	if res = Run(context.Background(), restock(), map[string]string{"part": "P", "machine": "M"}, tools, Options{CanPropose: true}); res.Status != "failed" {
		t.Fatalf("run: %+v", res)
	}
}

func TestRequiredInputsAreAskedForBeforeAnythingRuns(t *testing.T) {
	tools := &fakeTools{}
	res := Run(context.Background(), restock(), map[string]string{"part": "  "}, tools, Options{CanPropose: true})
	if res.Status != "failed" || !strings.Contains(res.Message, "Part code is needed") || len(tools.calls) != 0 {
		t.Fatalf("run: %+v calls %d", res, len(tools.calls))
	}
}

func TestATraceKeepsShortFieldsNotDocumentText(t *testing.T) {
	long := strings.Repeat("private document text ", 100)
	tools := &fakeTools{reply: map[string]map[string]any{ToolSearch: {
		"found": true, "summary": "Two tickets match.",
		"citations":  []map[string]any{{"text": long}, {"text": long}},
		"graph_path": []string{"a"}, "text": long,
	}}}
	d := Definition{Steps: []Step{{ID: "find", Type: StepSearch, Params: map[string]string{"query": "seal"}}}}
	res := Run(context.Background(), d, nil, tools, Options{})
	out := res.Steps[0].Output
	if out["found"] != "true" || out["summary"] != "Two tickets match." || out["sources"] != "2" {
		t.Fatalf("output: %v", out)
	}
	for k, v := range out {
		if strings.Contains(v, "private document text") || len(v) > maxValueLength {
			t.Fatalf("%s holds document text or is unbounded", k)
		}
	}
}

func TestAStepThatHangsEndsTheRun(t *testing.T) {
	old := stepTimeout
	stepTimeout = 20 * time.Millisecond
	defer func() { stepTimeout = old }()
	tools := &fakeTools{slow: true}
	res := Run(context.Background(), restock(), map[string]string{"part": "P", "machine": "M"}, tools, Options{CanPropose: true})
	if res.Status != "failed" || len(res.Steps) != 1 || len(tools.calls) != 1 {
		t.Fatalf("run: %+v", res)
	}
}

func TestComparisons(t *testing.T) {
	for _, c := range []struct {
		actual, op, want string
		ok               bool
	}{
		{"1", "lt", "2", true}, {"2", "lt", "2", false}, {"2", "lte", "2", true}, {"3", "gt", "2", true}, {"2", "gte", "3", false},
		{"10", "gt", "9", true}, // numbers, not text
		{"B-14", "eq", "b-14", true}, {"B-14", "neq", "B-15", true}, {"", "lt", "2", false}, {"abc", "gt", "2", false},
	} {
		if got := holds(c.actual, c.op, c.want); got != c.ok {
			t.Errorf("%q %s %q = %v, want %v", c.actual, c.op, c.want, got, c.ok)
		}
	}
}

func TestToolsNeededForThePolicy(t *testing.T) {
	got := strings.Join(ToolsNeeded(restock()), ",")
	if got != ToolStock+","+ToolPropose {
		t.Fatalf("tools: %s", got)
	}
}
