// Package workflow is a fixed plan of steps that runs through the same tools an agent has, and can only ever
// propose.
//
// A workflow is an agent whose plan is written down instead of chosen by a model. It has typed inputs and a short
// list of steps: search, check stock, stop unless a condition holds, propose a work order, say a result. Nothing
// can change a system: the only action is a proposal, which waits for a person to confirm it in Activity. Confirming
// is not a step, validation refuses a definition that names it, and the runner refuses to call it even if a
// definition got past validation.
//
// The package is pure. The service that runs a workflow supplies the tools; the service that stores one uses
// Validate. That is why both share it.
package workflow

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Step types. Every one is something the system really does.
const (
	StepSearch     = "search"      // search the knowledge graph
	StepStock      = "stock"       // look up a part's quantity and bin
	StepStopUnless = "stop_unless" // end the run, successfully, unless a condition holds
	StepPropose    = "propose"     // propose a work order; a person confirms it later
	StepResult     = "result"      // say what the run found
)

// Tool names the runner may call. Confirming a work order is deliberately not here.
const (
	ToolSearch  = "search_knowledge"
	ToolStock   = "check_inventory"
	ToolPropose = "propose_action"
)

const (
	MaxSteps       = 12
	MaxInputs      = 6
	MaxParamLength = 500
	StepTimeout    = 20 * time.Second
	RunTimeout     = 60 * time.Second
	maxValueLength = 300
)

// Input is something the person supplies when they start the workflow.
type Input struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// Condition compares one earlier value with a fixed one. Ref is "steps.<id>.<field>" or "input.<name>"; Op is one of
// lt, lte, gt, gte, eq, neq.
type Condition struct {
	Ref   string `json:"ref"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// Step is one thing the workflow does. Params hold text that may refer to inputs and earlier steps with
// {{input.name}} and {{steps.id.field}}; nothing else is evaluated.
type Step struct {
	ID      string            `json:"id"`
	Type    string            `json:"type"`
	Title   string            `json:"title,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Unless  *Condition        `json:"unless,omitempty"` // for stop_unless
	Message string            `json:"message,omitempty"`
}

// Definition is a whole workflow.
type Definition struct {
	Inputs []Input `json:"inputs"`
	Steps  []Step  `json:"steps"`
}

var (
	idRE    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,23}$`)
	refRE   = regexp.MustCompile(`\{\{\s*([a-z0-9_.]+)\s*\}\}`)
	stepRef = regexp.MustCompile(`^steps\.([a-z][a-z0-9_]*)\.([a-z][a-z0-9_]*)$`)
	inRef   = regexp.MustCompile(`^input\.([a-z][a-z0-9_]*)$`)
)

// stepTimeout is StepTimeout; tests shorten it.
var stepTimeout = StepTimeout

// required says which params each step type needs, and which it may have.
var params = map[string]struct{ required, optional []string }{
	StepSearch:     {required: []string{"query"}},
	StepStock:      {required: []string{"part_code"}},
	StepPropose:    {required: []string{"machine_code", "assignee", "due"}, optional: []string{"description"}},
	StepStopUnless: {},
	StepResult:     {},
}

// Fields a step makes available to later steps.
var fields = map[string][]string{
	StepSearch:  {"found", "summary", "sources"},
	StepStock:   {"part_code", "qty", "bin"},
	StepPropose: {"proposal_id", "read_back", "blocked"},
}

// ToolFor returns the tool a step uses, or "" for steps that call none.
func ToolFor(stepType string) string {
	switch stepType {
	case StepSearch:
		return ToolSearch
	case StepStock:
		return ToolStock
	case StepPropose:
		return ToolPropose
	}
	return ""
}

// ToolsNeeded lists the tools a definition uses, for building the policy a run is held to.
func ToolsNeeded(d Definition) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range d.Steps {
		if t := ToolFor(s.Type); t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// Validate checks a definition completely. The error says what to fix and never includes input values.
func Validate(d Definition) error {
	if len(d.Steps) == 0 {
		return fmt.Errorf("add at least one step")
	}
	if len(d.Steps) > MaxSteps {
		return fmt.Errorf("a workflow has at most %d steps", MaxSteps)
	}
	if len(d.Inputs) > MaxInputs {
		return fmt.Errorf("a workflow asks for at most %d inputs", MaxInputs)
	}
	inputs := map[string]bool{}
	for i, in := range d.Inputs {
		if !idRE.MatchString(in.Name) {
			return fmt.Errorf("input %d: the name must be lower-case letters, digits and underscores, starting with a letter", i+1)
		}
		if inputs[in.Name] {
			return fmt.Errorf("input %q is listed twice", in.Name)
		}
		inputs[in.Name] = true
		if len(in.Label) > 80 {
			return fmt.Errorf("input %q: the label is too long", in.Name)
		}
	}
	seen := map[string]string{} // step id -> type, for steps already passed
	for i, s := range d.Steps {
		at := fmt.Sprintf("step %d", i+1)
		if !idRE.MatchString(s.ID) {
			return fmt.Errorf("%s: the id must be lower-case letters, digits and underscores, starting with a letter", at)
		}
		if _, dup := seen[s.ID]; dup {
			return fmt.Errorf("%s: the id %q is used twice", at, s.ID)
		}
		spec, ok := params[s.Type]
		if !ok {
			// Includes anything that would confirm or write: it is not a step type, so it cannot be named.
			return fmt.Errorf("%s: %q is not a step this workflow can run (steps are search, stock, stop_unless, propose and result)", at, s.Type)
		}
		for k := range s.Params {
			if !contains(spec.required, k) && !contains(spec.optional, k) {
				return fmt.Errorf("%s: %q does not take %q", at, s.Type, k)
			}
		}
		for _, k := range spec.required {
			if strings.TrimSpace(s.Params[k]) == "" {
				return fmt.Errorf("%s: %q needs %q", at, s.Type, k)
			}
		}
		for k, v := range s.Params {
			if len(v) > MaxParamLength {
				return fmt.Errorf("%s: %q is too long", at, k)
			}
			if err := checkRefs(v, inputs, seen); err != nil {
				return fmt.Errorf("%s, %q: %w", at, k, err)
			}
		}
		if s.Type == StepStopUnless {
			if s.Unless == nil {
				return fmt.Errorf("%s: stop_unless needs a condition", at)
			}
			if err := checkCondition(*s.Unless, inputs, seen); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
		} else if s.Unless != nil {
			return fmt.Errorf("%s: only stop_unless takes a condition", at)
		}
		if len(s.Message) > MaxParamLength {
			return fmt.Errorf("%s: the message is too long", at)
		}
		if err := checkRefs(s.Message, inputs, seen); err != nil {
			return fmt.Errorf("%s, message: %w", at, err)
		}
		seen[s.ID] = s.Type
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// checkRef accepts input.<declared> and steps.<earlier>.<a field that step type provides>.
func checkRef(ref string, inputs map[string]bool, before map[string]string) error {
	if m := inRef.FindStringSubmatch(ref); m != nil {
		if !inputs[m[1]] {
			return fmt.Errorf("there is no input called %q", m[1])
		}
		return nil
	}
	if m := stepRef.FindStringSubmatch(ref); m != nil {
		typ, ok := before[m[1]]
		if !ok {
			return fmt.Errorf("%q must refer to a step that comes earlier", m[1])
		}
		if !contains(fields[typ], m[2]) {
			return fmt.Errorf("a %s step does not provide %q", typ, m[2])
		}
		return nil
	}
	return fmt.Errorf("%q is not something a step can use (use input.name or steps.id.field)", ref)
}

func checkRefs(text string, inputs map[string]bool, before map[string]string) error {
	if strings.Count(text, "{{") != len(refRE.FindAllString(text, -1)) {
		return fmt.Errorf("a {{ is not closed or not a reference")
	}
	for _, m := range refRE.FindAllStringSubmatch(text, -1) {
		if err := checkRef(m[1], inputs, before); err != nil {
			return err
		}
	}
	return nil
}

var ops = map[string]bool{"lt": true, "lte": true, "gt": true, "gte": true, "eq": true, "neq": true}

func checkCondition(c Condition, inputs map[string]bool, before map[string]string) error {
	if err := checkRef(c.Ref, inputs, before); err != nil {
		return err
	}
	if !ops[c.Op] {
		return fmt.Errorf("the comparison must be one of lt, lte, gt, gte, eq, neq")
	}
	if len(c.Value) > 80 {
		return fmt.Errorf("the value to compare with is too long")
	}
	return nil
}

// --- running --------------------------------------------------------------------------------------------------------

// Tools is what a run may call. The service supplies it, already bound to the caller's tenant and policy.
type Tools interface {
	Call(ctx context.Context, tool string, args map[string]any) (map[string]any, error)
}

// StepRun is what one step did, for the person reading the trace.
type StepRun struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Title      string            `json:"title,omitempty"`
	Status     string            `json:"status"` // completed, stopped, failed, skipped
	StartedAt  time.Time         `json:"started_at"`
	DurationMS int64             `json:"duration_ms"`
	Input      map[string]string `json:"input,omitempty"`
	Output     map[string]string `json:"output,omitempty"`
	Error      string            `json:"error,omitempty"`
}

// Result is a whole run.
type Result struct {
	Status  string    `json:"status"` // completed, stopped, failed
	Message string    `json:"message,omitempty"`
	Steps   []StepRun `json:"steps"`
	// Proposals made by this run, each waiting for a person to confirm it.
	Proposals []string `json:"proposals,omitempty"`
}

// Options say who is running and what they may do.
type Options struct {
	// CanPropose is whether the caller holds the work-order permission. Without it a propose step fails before any
	// call is made.
	CanPropose bool
	Now        func() time.Time
}

// Run executes a validated definition. It never panics on bad input; it records what each step did and stops at the
// first failure. Tool names are fixed by step type, and confirming is refused here as well as in Validate.
func Run(ctx context.Context, d Definition, in map[string]string, tools Tools, o Options) Result {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	res := Result{Steps: []StepRun{}}
	if err := Validate(d); err != nil {
		res.Status, res.Message = "failed", "this workflow is not valid: "+err.Error()
		return res
	}
	for _, inp := range d.Inputs {
		if inp.Required && strings.TrimSpace(in[inp.Name]) == "" {
			res.Status, res.Message = "failed", fmt.Sprintf("%s is needed to start this workflow", labelOf(inp))
			return res
		}
	}
	ctx, cancel := context.WithTimeout(ctx, RunTimeout)
	defer cancel()
	scope := map[string]string{}
	for k, v := range in {
		scope["input."+k] = clip(v)
	}
	for _, s := range d.Steps {
		started := now()
		sr := StepRun{ID: s.ID, Type: s.Type, Title: s.Title, StartedAt: started}
		finish := func(status string) {
			sr.Status, sr.DurationMS = status, now().Sub(started).Milliseconds()
			res.Steps = append(res.Steps, sr)
		}
		if err := ctx.Err(); err != nil {
			sr.Error = "the run took too long"
			finish("failed")
			res.Status, res.Message = "failed", sr.Error
			return res
		}
		args := map[string]string{}
		for k, v := range s.Params {
			args[k] = substitute(v, scope)
		}
		sr.Input = args

		switch s.Type {
		case StepStopUnless:
			sr.Input = map[string]string{"ref": s.Unless.Ref, "op": s.Unless.Op, "value": s.Unless.Value, "actual": scope[s.Unless.Ref]}
			if holds(scope[s.Unless.Ref], s.Unless.Op, s.Unless.Value) {
				finish("completed")
				continue
			}
			finish("stopped")
			res.Status, res.Message = "stopped", substitute(s.Message, scope)
			if res.Message == "" {
				res.Message = "Stopped: the condition was not met."
			}
			return res

		case StepResult:
			finish("completed")
			res.Status, res.Message = "completed", substitute(s.Message, scope)
			return res

		default:
			tool := ToolFor(s.Type)
			if tool == "" || !allowedTool(tool) {
				sr.Error = "this step cannot be run"
				finish("failed")
				res.Status, res.Message = "failed", sr.Error
				return res
			}
			if s.Type == StepPropose && !o.CanPropose {
				sr.Error = "you do not have permission to propose work orders"
				finish("failed")
				res.Status, res.Message = "failed", sr.Error
				return res
			}
			stepCtx, stop := context.WithTimeout(ctx, stepTimeout)
			out, err := tools.Call(stepCtx, tool, toArgs(args))
			stop()
			if err != nil {
				sr.Error = clip(err.Error())
				finish("failed")
				res.Status, res.Message = "failed", sr.Error
				return res
			}
			if e, _ := out["error"].(string); e != "" {
				sr.Error = clip(e)
				finish("failed")
				res.Status, res.Message = "failed", sr.Error
				return res
			}
			shown := summarise(s.Type, out)
			sr.Output = shown
			for k, v := range shown {
				scope["steps."+s.ID+"."+k] = v
			}
			if s.Type == StepPropose {
				if id := shown["proposal_id"]; id != "" {
					res.Proposals = append(res.Proposals, id)
				}
			}
			finish("completed")
		}
	}
	res.Status = "completed"
	return res
}

// allowedTool is the second lock after Validate: only the three tools a workflow may use. Confirming a work order
// (confirm_and_execute, confirm_action or anything else) is not on the list.
func allowedTool(tool string) bool {
	return tool == ToolSearch || tool == ToolStock || tool == ToolPropose
}

func labelOf(i Input) string {
	if i.Label != "" {
		return i.Label
	}
	return i.Name
}

func toArgs(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxValueLength {
		return s[:maxValueLength]
	}
	return s
}

// substitute replaces {{ref}} with the value in scope (empty when absent). Values are text only: nothing is evaluated.
func substitute(text string, scope map[string]string) string {
	return refRE.ReplaceAllStringFunc(text, func(m string) string {
		return scope[strings.TrimSpace(strings.Trim(m, "{}"))]
	})
}

// summarise keeps what a person needs to read in the trace and what later steps may use: a few short fields, never
// the text of a document.
func summarise(stepType string, out map[string]any) map[string]string {
	res := map[string]string{}
	str := func(k string) {
		switch v := out[k].(type) {
		case string:
			if v != "" {
				res[k] = clip(v)
			}
		case float64:
			res[k] = strconv.FormatFloat(v, 'f', -1, 64)
		case int:
			res[k] = strconv.Itoa(v)
		case bool:
			res[k] = strconv.FormatBool(v)
		}
	}
	switch stepType {
	case StepSearch:
		str("found")
		str("summary")
		if cs, ok := out["citations"].([]map[string]any); ok {
			res["sources"] = strconv.Itoa(len(cs))
		} else if cs, ok := out["citations"].([]any); ok {
			res["sources"] = strconv.Itoa(len(cs))
		}
	case StepStock:
		str("part_code")
		str("qty")
		str("bin")
	case StepPropose:
		str("proposal_id")
		str("read_back")
		str("blocked")
	}
	return res
}

// holds compares two values as numbers when both are numbers, otherwise as text.
func holds(actual, op, want string) bool {
	a, errA := strconv.ParseFloat(strings.TrimSpace(actual), 64)
	b, errB := strconv.ParseFloat(strings.TrimSpace(want), 64)
	if errA == nil && errB == nil {
		switch op {
		case "lt":
			return a < b
		case "lte":
			return a <= b
		case "gt":
			return a > b
		case "gte":
			return a >= b
		case "eq":
			return a == b
		case "neq":
			return a != b
		}
		return false
	}
	switch op {
	case "eq":
		return strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(want))
	case "neq":
		return !strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(want))
	}
	return false // a missing or non-numeric value never satisfies an ordering, so the run stops rather than guesses
}
