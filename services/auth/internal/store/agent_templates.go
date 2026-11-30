package store

import "github.com/rippleops/rippleops/packages/go/agentpolicy"

// AgentTemplate is a ready-made agent in the library. Using one copies it into the organisation as a draft.
type AgentTemplate struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Instructions string   `json:"instructions"`
	Tools        []string `json:"tools"`
	Audience     string   `json:"audience"`
}

// AgentTemplates is the library. Each one is a real, narrow job: what it may do is the point.
func AgentTemplates() []AgentTemplate {
	return []AgentTemplate{
		{
			ID: "maintenance-advisor", Name: "Maintenance advisor", Audience: "Technicians",
			Description: "Diagnoses a fault from past tickets and procedures, checks the part, and can raise a work order after you confirm.",
			Instructions: "You help maintenance technicians fix machine faults. Start from what was done before: name the ticket or procedure you used. " +
				"Prefer fixes that worked on the same machine. Before suggesting a part, check that it is in stock and say which bin it is in. " +
				"Never guess a part number, machine or person. Ask for what is missing. Only propose a work order when the person asks for one.",
			Tools: []string{agentpolicy.ToolSearch, agentpolicy.ToolInventory, agentpolicy.ToolPropose},
		},
		{
			ID: "stores-inventory", Name: "Stores and inventory", Audience: "Stores team",
			Description: "Answers stock questions: quantity, bin and aisle. Read only; it cannot create work orders.",
			Instructions: "You answer questions about spare parts. Give the quantity and the bin first, then anything else that helps. " +
				"If a part is out of stock, say so plainly and name what the records show about alternatives. You cannot create orders; say so if asked.",
			Tools: []string{agentpolicy.ToolInventory, agentpolicy.ToolSearch},
		},
		{
			ID: "shift-handover", Name: "Shift handover", Audience: "Supervisors",
			Description: "Summarises recent problems and fixes for a machine or line so the next shift starts informed. Read only.",
			Instructions: "You prepare shift handovers. For the machine or line the person names, give at most three short sentences: what went wrong recently, " +
				"what fixed it, and what is still open. Cite the ticket ids. If the records show nothing recent, say that instead of filling the gap.",
			Tools: []string{agentpolicy.ToolSearch},
		},
		{
			ID: "knowledge-capture", Name: "Knowledge capture", Audience: "Senior technicians",
			Description: "Saves a fix you describe into the graph so the next person finds it. Can also search what is already known.",
			Instructions: "You help experienced technicians record what they know. When they describe a fix, repeat it back in one sentence with the machine and the fault, " +
				"then save it. Check first whether the graph already holds the same fix and say so.",
			Tools: []string{agentpolicy.ToolSearch, agentpolicy.ToolCaptureFix},
		},
	}
}

func AgentTemplateByID(id string) (AgentTemplate, bool) {
	for _, t := range AgentTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return AgentTemplate{}, false
}
