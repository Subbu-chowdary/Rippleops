package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

const intentSystem = `You classify plant-floor voice intents. Reply with ONE token only from:
search_knowledge|check_inventory|propose_work_order|confirm_action|capture_fix
No punctuation.`

const speakSystem = `You are a plant maintenance assistant answering a technician's question out loud.
Answer the question itself in one or two short sentences, using only the evidence JSON. Name the source briefly
(for example "per the compressor SOP, step 4" or "ticket MT-1042"); never read out ids, file names or brackets.
If the evidence does not answer the question, say you do not have that in the plant records and name one thing you
can look up instead. Reply in the language of the question (Telugu, Hindi or English, mixed as the person mixed it).
No markdown, no lists, no preamble.`

const slotsSystem = `Extract slots from a plant voice utterance. Reply JSON only:
{"machine_code":"","part_code":"","assignee":"","due":"","fault":"","confirm":false}
Use empty string when unknown. Defaults for this plant: machine LINE3-COMP, part SEAL-DV-22, assignee Ravi, due today.`

// ClassifyIntentLLM uses Flash; returns empty string on failure (caller falls back).
func (c *Client) ClassifyIntentLLM(ctx context.Context, text, language string) (string, error) {
	user := fmt.Sprintf("language=%s\nutterance=%s", language, text)
	out, err := c.Generate(ctx, intentSystem, user, 16)
	if err != nil {
		return "", err
	}
	out = strings.ToLower(strings.TrimSpace(out))
	out = strings.Trim(out, "`\"'. ")
	switch out {
	case "search_knowledge", "check_inventory", "propose_work_order", "confirm_action", "capture_fix":
		return out, nil
	default:
		// tolerate "Intent: search_knowledge"
		for _, cand := range []string{"search_knowledge", "check_inventory", "propose_work_order", "confirm_action", "capture_fix"} {
			if strings.Contains(out, cand) {
				return cand, nil
			}
		}
		return "", fmt.Errorf("unrecognized intent %q", out)
	}
}

// SpeakFromEvidenceLLM polishes a short spoken answer from evidence JSON.
func (c *Client) SpeakFromEvidenceLLM(ctx context.Context, language, question string, evidence map[string]any, fallback string) (string, error) {
	raw, _ := json.Marshal(evidence)
	if len(raw) > 2500 {
		raw = raw[:2500]
	}
	// The question was missing, so the model summarised the evidence instead of answering what was asked.
	user := fmt.Sprintf("language=%s\nquestion=%s\nfallback=%s\nevidence=%s", language, question, fallback, string(raw))
	out, err := c.Generate(ctx, speakSystem, user, 160)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", fmt.Errorf("empty speak")
	}
	return out, nil
}

// SlotResult holds extracted fields for inventory / WO / fix.
type SlotResult struct {
	MachineCode string `json:"machine_code"`
	PartCode    string `json:"part_code"`
	Assignee    string `json:"assignee"`
	Due         string `json:"due"`
	Fault       string `json:"fault"`
	Confirm     bool   `json:"confirm"`
}

func (c *Client) ExtractSlots(ctx context.Context, text, language string) (SlotResult, error) {
	var zero SlotResult
	user := fmt.Sprintf("language=%s\nutterance=%s", language, text)
	out, err := c.Generate(ctx, slotsSystem, user, 120)
	if err != nil {
		return zero, err
	}
	out = strings.TrimSpace(out)
	out = strings.TrimPrefix(out, "```json")
	out = strings.TrimPrefix(out, "```")
	out = strings.TrimSuffix(out, "```")
	out = strings.TrimSpace(out)
	var slots SlotResult
	if err := json.Unmarshal([]byte(out), &slots); err != nil {
		return zero, fmt.Errorf("slots json: %w (%s)", err, truncate(out, 120))
	}
	if slots.MachineCode == "" {
		slots.MachineCode = "LINE3-COMP"
	}
	if slots.PartCode == "" {
		slots.PartCode = "SEAL-DV-22"
	}
	if slots.Assignee == "" {
		slots.Assignee = "Ravi"
	}
	if slots.Due == "" {
		slots.Due = "today"
	}
	if slots.Fault == "" {
		slots.Fault = "pressure drop"
	}
	return slots, nil
}

// SpeakAsAgent writes the spoken reply the way a configured agent should: its instructions shape the tone and what
// to emphasise, but the facts must come only from the evidence.
func (c *Client) SpeakAsAgent(ctx context.Context, instructions, language string, evidence map[string]any, fallback string) (string, error) {
	raw, _ := json.Marshal(evidence)
	if len(raw) > 2500 {
		raw = raw[:2500]
	}
	system := speakSystem + "\nYou are a configured agent. Follow these instructions about how to answer, but state only facts that are in the evidence; never add facts of your own:\n" + strings.TrimSpace(instructions)
	user := fmt.Sprintf("language=%s\nfallback=%s\nevidence=%s", language, fallback, string(raw))
	out, err := c.Generate(ctx, system, user, 160)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", fmt.Errorf("empty speak")
	}
	return out, nil
}
