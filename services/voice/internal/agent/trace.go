package agent

import "fmt"

// buildTrace lists the steps of a turn using only timings the runner actually measured.
// Intents without per-step timers report the remaining wall time as one step.
func buildTrace(req TurnRequest, out TurnResponse) []TraceStep {
	var steps []TraceStep
	if req.Interrupted {
		steps = append(steps, TraceStep{Name: "interrupt", Detail: "previous reply was cut off by the user"})
	}
	steps = append(steps, TraceStep{
		Name: "intent", MS: out.IntentMS,
		Detail: fmt.Sprintf("%s via %s", out.Intent, orDefault(out.IntentSource, "rules")),
	})
	rest := out.LatencyMS - out.IntentMS
	if rest < 0 {
		rest = 0
	}
	switch out.Intent {
	case "check_inventory":
		steps = append(steps, TraceStep{Name: "graph.inventory", MS: rest, Detail: "stock lookup and spoken reply"})
	case "propose_work_order":
		steps = append(steps, TraceStep{Name: "actions.propose", MS: rest, Detail: "preview only, no side effect"})
		if len(out.Conflicts) > 0 {
			steps = append(steps, TraceStep{Name: "conflict.check", Detail: fmt.Sprintf("%d unresolved conflict(s) on this machine", len(out.Conflicts))})
		}
	case "confirm_action":
		if out.Blocked {
			steps = append(steps, TraceStep{Name: "conflict.check", MS: rest, Detail: fmt.Sprintf("blocked: %d unresolved conflict(s)", len(out.Conflicts))})
		} else {
			steps = append(steps, TraceStep{Name: "actions.confirm", MS: rest, Detail: "work order written after confirmation"})
		}
	case "capture_fix":
		steps = append(steps, TraceStep{Name: "graph.capture_fix", MS: rest, Detail: "fix stored as new evidence"})
	default:
		steps = append(steps, TraceStep{Name: "graph.search", MS: out.RetrieveMS, Detail: searchDetail(out)})
		mode := "template"
		if out.LLMUsed {
			mode = "llm"
		}
		steps = append(steps, TraceStep{Name: "speak", MS: out.SpeakMS, Detail: mode})
	}
	return steps
}

func searchDetail(out TurnResponse) string {
	ev, _ := out.Evidence.(map[string]any)
	chunks := 0
	if cs, ok := ev["chunks"].([]any); ok {
		chunks = len(cs)
	}
	path := 0
	if ps, ok := ev["graph_path"].([]any); ok {
		path = len(ps)
	}
	ranker, _ := ev["ranker"].(string)
	d := fmt.Sprintf("%d chunks, %d graph nodes", chunks, path)
	if ranker != "" {
		d += ", ranker=" + ranker
	}
	if out.CacheHit {
		d += ", cache hit"
	}
	return d
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
