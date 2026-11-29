package agent

import (
	"fmt"
	"strings"
	"unicode"
)

// speakFromEvidence builds SpokenText from retrieval evidence (no canned demo lines).
func speakFromEvidence(lang string, evidence map[string]any) string {
	chunks := asMapSlice(evidence["chunks"])
	path := asStringSlice(evidence["graph_path"])
	tickets := asStringSlice(evidence["ticket_ids"])
	parts := asStringSlice(evidence["part_codes"])
	owners := asStringSlice(evidence["owners"])

	if len(chunks) == 0 && len(path) == 0 {
		return localized(lang, "no_hit", nil)
	}

	snippet := ""
	docID := ""
	page := ""
	if len(chunks) > 0 {
		c := chunks[0]
		snippet = truncate(asString(c["text"]), 160)
		docID = asString(c["doc_id"])
		if p, ok := c["page"]; ok {
			page = fmt.Sprint(p)
		}
	}

	machine := machineFromPath(path)
	part := first(parts)
	if part == "" {
		part = partFromPath(path)
	}

	args := map[string]string{
		"snippet": snippet,
		"doc":     docID,
		"page":    page,
		"path":    strings.Join(path, " → "),
		"ticket":  first(tickets),
		"part":    part,
		"machine": machine,
		"owner":   first(owners),
	}
	return localized(lang, "search", args)
}

func machineFromPath(path []string) string { return idFromPath(path, "Machine:") }

func partFromPath(path []string) string { return idFromPath(path, "Part:") }

// idFromPath returns the id of the first graph-path entry with the exact "Kind:" prefix.
func idFromPath(path []string, prefix string) string {
	for _, p := range path {
		if id, ok := strings.CutPrefix(p, prefix); ok {
			return id
		}
	}
	return ""
}

func speakInventory(lang string, stock map[string]any) string {
	return localized(lang, "inventory", map[string]string{
		"qty":  fmt.Sprint(stock["qty"]),
		"bin":  fmt.Sprint(stock["bin"]),
		"part": firstNonEmpty(fmt.Sprint(stock["part_code"]), "SEAL-DV-22"),
	})
}

func speakPropose(lang, readBack string) string {
	return localized(lang, "propose", map[string]string{"read_back": readBack})
}

func speakConfirm(lang string, wo map[string]any) string {
	id := firstNonEmpty(fmt.Sprint(wo["id"]), fmt.Sprint(wo["work_order_id"]), "WO")
	return localized(lang, "confirm", map[string]string{"id": id})
}

func speakConfirmClarify(lang string) string {
	return localized(lang, "confirm_clarify", nil)
}

func speakFix(lang string, n map[string]any) string {
	id := firstNonEmpty(fmt.Sprint(n["id"]), "Fix")
	return localized(lang, "fix", map[string]string{"id": id})
}

func localized(lang, kind string, args map[string]string) string {
	te := strings.HasPrefix(strings.ToLower(lang), "te")
	hi := strings.HasPrefix(strings.ToLower(lang), "hi")
	switch kind {
	case "no_hit":
		if te {
			return "Graph lo match kanipinchaledu. Query marchi try cheyandi."
		}
		if hi {
			return "Graph mein koi match nahi mila. Query badal kar try karein."
		}
		return "No matching evidence in the plant graph. Try a different query."
	case "search":
		base := args["snippet"]
		if base == "" {
			base = args["path"]
		}
		cite := ""
		if args["doc"] != "" {
			cite = fmt.Sprintf(" [%s p.%s]", args["doc"], args["page"])
		}
		extra := ""
		if args["machine"] != "" {
			extra += " Machine " + args["machine"] + "."
		}
		if args["ticket"] != "" {
			extra += " Ticket " + args["ticket"] + "."
		}
		if args["part"] != "" {
			extra += " Part " + args["part"] + "."
		}
		if args["owner"] != "" {
			extra += " Owner " + args["owner"] + "."
		}
		if args["path"] != "" && args["machine"] == "" {
			extra += " Path: " + args["path"] + "."
		}
		if te {
			lead := "Plant evidence: "
			if args["machine"] != "" {
				lead = args["machine"] + " gurinchi: "
			}
			return lead + endSentence(base) + cite + extra
		}
		if hi {
			lead := "Plant evidence: "
			if args["machine"] != "" {
				lead = args["machine"] + " ke baare mein: "
			}
			return lead + endSentence(base) + cite + extra
		}
		lead := "From the plant graph: "
		if args["machine"] != "" {
			lead = "On " + args["machine"] + ": "
		}
		return lead + endSentence(base) + cite + extra
	case "conflict_warning":
		if te {
			return "Gamanika: ee machine gurinchi sources lo vyatyasam undi. Order create cheyyadaniki mundu conflict resolve cheyali."
		}
		if hi {
			return "Dhyan dein: is machine ke baare mein sources alag-alag batate hain. Order banane se pehle conflict resolve karna hoga."
		}
		return "Heads up: sources disagree about this machine. The conflict must be resolved before the order can be created."
	case "conflict_blocked":
		if te {
			return "Work order ippude create cheyyalenu. Sources lo conflict ainka resolve kaaledu. Conflicts lo resolve chesi malli confirm cheyandi."
		}
		if hi {
			return "Abhi work order nahi ban sakta. Sources ka conflict abhi resolve nahi hua. Conflicts mein resolve karke phir confirm karein."
		}
		return "I can't create that work order yet. Sources disagree and the conflict is unresolved. Resolve it in Conflicts, then confirm again."
	case "inventory":
		if te {
			return fmt.Sprintf("Stores lo %s %s unnayi, bin %s.", args["qty"], args["part"], args["bin"])
		}
		if hi {
			return fmt.Sprintf("Stores mein %s %s hain, bin %s.", args["qty"], args["part"], args["bin"])
		}
		return fmt.Sprintf("%s units of %s in bin %s.", args["qty"], args["part"], args["bin"])
	case "propose":
		if te {
			return "Confirm chestunnanu: " + args["read_back"]
		}
		if hi {
			return "Confirm karun: " + args["read_back"]
		}
		return "Please confirm: " + args["read_back"]
	case "confirm":
		if te {
			return "Work order " + args["id"] + " create ayyindi. Graph lo ActionEvent update ayyindi."
		}
		if hi {
			return "Work order " + args["id"] + " create ho gaya. Graph mein ActionEvent update hua."
		}
		return "Work order " + args["id"] + " created and recorded on the graph."
	case "confirm_clarify":
		if te {
			return "Confirm cheyadaniki pending proposal ledu. Mundu work order propose cheyyandi."
		}
		if hi {
			return "Confirm karne ke liye koi pending proposal nahi hai. Pehle work order propose karein."
		}
		return "Nothing to confirm yet — propose a work order first."
	case "fix":
		if te {
			return "Fix " + args["id"] + " capture ayyindi — next technician ki useful avutundi."
		}
		if hi {
			return "Fix " + args["id"] + " capture ho gaya — agli shift ke liye useful."
		}
		return "Fix " + args["id"] + " captured for the next technician."
	default:
		return ""
	}
}

func asMapSlice(v any) []map[string]any {
	switch t := v.(type) {
	case []any:
		out := make([]map[string]any, 0, len(t))
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case []map[string]any:
		return t
	default:
		return nil
	}
}

func asStringSlice(v any) []string {
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			s := fmt.Sprint(item)
			if s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return t
	default:
		return nil
	}
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	s := fmt.Sprint(v)
	if s == "<nil>" {
		return ""
	}
	return s
}

func first(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	return ss[0]
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" && s != "<nil>" {
			return s
		}
	}
	return ""
}

// truncate shortens s to at most n characters. It cuts at a sentence end when one falls in the
// second half of the limit, otherwise at a word boundary, and never splits a multi-byte character.
func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := r[:n]
	for i := len(cut) - 1; i >= n/2; i-- {
		if cut[i] == '.' || cut[i] == '!' || cut[i] == '?' {
			return string(cut[:i+1])
		}
	}
	for i := len(cut) - 1; i > 0; i-- {
		if unicode.IsSpace(cut[i]) {
			return strings.TrimRight(string(cut[:i]), " ,;:") + "…"
		}
	}
	return string(cut) + "…"
}

// endSentence closes a snippet with exactly one full stop (none after an ellipsis or other terminal punctuation).
func endSentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") || strings.HasSuffix(s, "…") {
		return s
	}
	return s + "."
}

func asAnySlice(v any) []any {
	if xs, ok := v.([]any); ok {
		return xs
	}
	return nil
}
