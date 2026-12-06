package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/agentpolicy"
	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/redact"
	"github.com/rippleops/rippleops/services/auth/internal/store"
)

// agentStore is the part of the store the agent endpoints use. A fake implements it in tests.
type agentStore interface {
	graphStore
	CreateAgent(ctx context.Context, a store.Agent) (store.Agent, error)
	GetAgent(ctx context.Context, id string) (store.Agent, error)
	ListAgents(ctx context.Context, orgID string, publishedOnly bool) ([]store.Agent, error)
	UpdateAgent(ctx context.Context, a store.Agent) (store.Agent, error)
	SetAgentStatus(ctx context.Context, id, status string) (store.Agent, error)
	DeleteAgent(ctx context.Context, id string) error
	RecordRun(ctx context.Context, r store.AgentRun) error
	ListRuns(ctx context.Context, orgID, agentID string, limit int) ([]store.AgentRun, error)
	ListAgentVersions(ctx context.Context, orgID, agentID string, limit int) ([]store.AgentVersion, error)
	ExportRuns(ctx context.Context, orgID string, from, to time.Time, limit int) ([]store.AgentRun, error)
}

// agentModels are the model ids an agent may choose. They come from the environment, so an operator decides what is allowed.
type agentModels struct{ Text, Live []string }

func modelsFromEnv() agentModels {
	text := agentpolicy.ParseList(os.Getenv("RIPPLEOPS_TEXT_MODELS"))
	if len(text) == 0 {
		def := os.Getenv("GEMINI_VOICE_LLM_MODEL")
		if def == "" {
			def = "gemini-2.0-flash"
		}
		text = []string{def}
	}
	live := agentpolicy.ParseList(os.Getenv("RIPPLEOPS_LIVE_MODELS"))
	if len(live) == 0 {
		def := os.Getenv("GEMINI_LIVE_MODEL")
		if def == "" {
			def = "gemini-2.5-flash-native-audio-preview-09-2025"
		}
		live = []string{def}
	}
	return agentModels{Text: text, Live: live}
}

type agentBody struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Instructions string   `json:"instructions"`
	Tools        []string `json:"tools"`
	TextModel    string   `json:"text_model"`
	LiveModel    string   `json:"live_model"`
	GraphID      string   `json:"graph_id"`
	TemplateID   string   `json:"template_id"`
	// Note says why, for the version it creates ("Restored from v3"). Optional, and cut to 120 characters.
	Note string `json:"note"`
}

func (b agentBody) input() agentpolicy.Input {
	g := b.GraphID
	if g == "" {
		g = authz.DefaultGraphID
	}
	return agentpolicy.Input{Name: b.Name, Description: b.Description, Instructions: b.Instructions, Tools: b.Tools, TextModel: b.TextModel, LiveModel: b.LiveModel, GraphID: g}
}

func agentErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "agent not found", http.StatusNotFound)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, "an agent with that name already exists in this graph", http.StatusConflict)
	case errors.Is(err, agentpolicy.ErrInvalid):
		http.Error(w, strings.TrimPrefix(err.Error(), "invalid agent: "), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest)
	}
}

func registerAgentRoutes(mux *http.ServeMux, st agentStore, jwtSecret string, models agentModels) {
	claims := func(w http.ResponseWriter, r *http.Request) *authz.Claims {
		c, err := claimsFrom(r, jwtSecret)
		if err != nil || c.OrgID == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return nil
		}
		return c
	}
	need := func(w http.ResponseWriter, r *http.Request, cp authz.Capability) *authz.Claims {
		c := claims(w, r)
		if c == nil {
			return nil
		}
		if !can(r.Context(), st, c, cp) {
			http.Error(w, "you do not have permission to do this", http.StatusForbidden)
			return nil
		}
		return c
	}
	// usable: the agent exists in the caller's organisation, and the caller may use it. An agent the caller cannot see is "not found".
	usable := func(ctx context.Context, c *authz.Claims, id string) (store.Agent, error) {
		a, err := st.GetAgent(ctx, id)
		if err != nil {
			return store.Agent{}, err
		}
		if a.OrgID != c.OrgID {
			return store.Agent{}, store.ErrNotFound
		}
		if a.Status != "published" && !can(ctx, st, c, authz.CapAgentsManage) {
			return store.Agent{}, store.ErrNotFound
		}
		if _, role, err := accessTo(ctx, st, c, a.GraphID); err != nil || !role.CanRead() {
			return store.Agent{}, store.ErrNotFound
		}
		return a, nil
	}

	mux.HandleFunc("GET /v1/agents/options", func(w http.ResponseWriter, r *http.Request) {
		if claims(w, r) == nil {
			return
		}
		writeJSON(w, map[string]any{"tools": agentpolicy.Tools(), "text_models": models.Text, "live_models": models.Live})
	})
	mux.HandleFunc("GET /v1/agents/templates", func(w http.ResponseWriter, r *http.Request) {
		if claims(w, r) == nil {
			return
		}
		writeJSON(w, map[string]any{"templates": store.AgentTemplates()})
	})

	mux.HandleFunc("GET /v1/agents", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		isAdmin := can(r.Context(), st, c, authz.CapAgentsManage)
		all, err := st.ListAgents(r.Context(), c.OrgID, !isAdmin)
		if err != nil {
			agentErr(w, err)
			return
		}
		want := r.URL.Query().Get("graph")
		out := []store.Agent{}
		for _, a := range all {
			if want != "" && a.GraphID != want {
				continue
			}
			if _, role, err := accessTo(r.Context(), st, c, a.GraphID); err != nil || !role.CanRead() {
				continue
			}
			out = append(out, a)
		}
		writeJSON(w, map[string]any{"agents": out})
	})

	mux.HandleFunc("POST /v1/agents", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapAgentsManage)
		if c == nil {
			return
		}
		var body agentBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if body.TemplateID != "" {
			t, ok := store.AgentTemplateByID(body.TemplateID)
			if !ok {
				http.Error(w, "unknown template", http.StatusBadRequest)
				return
			}
			// A template only fills what the caller left empty, so the builder can start from one and change it.
			if body.Name == "" {
				body.Name = t.Name
			}
			if body.Description == "" {
				body.Description = t.Description
			}
			if body.Instructions == "" {
				body.Instructions = t.Instructions
			}
			if len(body.Tools) == 0 {
				body.Tools = t.Tools
			}
		}
		in := body.input()
		if err := agentpolicy.Validate(in, models.Text, models.Live); err != nil {
			agentErr(w, err)
			return
		}
		if _, role, err := accessTo(r.Context(), st, c, in.GraphID); err != nil || !role.CanRead() {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		a, err := st.CreateAgent(store.WithChange(r.Context(), store.Change{By: c.UserID}), store.AgentFromInput(c.OrgID, c.UserID, in, body.TemplateID))
		if err != nil {
			agentErr(w, err)
			return
		}
		audit(r.Context(), st, c, "agent.create", a.ID, map[string]string{"name": a.Name, "graph_id": a.GraphID, "tools": strings.Join(a.Tools, " ")})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, a)
	})

	mux.HandleFunc("GET /v1/agents/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		a, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			agentErr(w, err)
			return
		}
		writeJSON(w, a)
	})

	// What the voice service enforces while this agent talks. It is called with the user's own token, so "may this
	// person use this agent" is decided here, once, by the same rules as everything else.
	mux.HandleFunc("GET /v1/agents/{id}/policy", func(w http.ResponseWriter, r *http.Request) {
		c := claims(w, r)
		if c == nil {
			return
		}
		a, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			agentErr(w, err)
			return
		}
		key, err := authz.GraphStoreKey(claimsKey(c), a.GraphID)
		if err != nil {
			http.Error(w, "agent not found", http.StatusNotFound)
			return
		}
		writeJSON(w, agentpolicy.Policy{AgentID: a.ID, Name: a.Name, Instructions: a.Instructions, Tools: a.Tools, TextModel: a.TextModel, LiveModel: a.LiveModel, GraphID: a.GraphID, StoreKey: key})
	})

	mux.HandleFunc("PUT /v1/agents/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapAgentsManage)
		if c == nil {
			return
		}
		cur, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			agentErr(w, err)
			return
		}
		var body agentBody
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&body); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if body.GraphID == "" {
			body.GraphID = cur.GraphID
		}
		in := body.input()
		if err := agentpolicy.Validate(in, models.Text, models.Live); err != nil {
			agentErr(w, err)
			return
		}
		if _, role, err := accessTo(r.Context(), st, c, in.GraphID); err != nil || !role.CanRead() {
			http.Error(w, "graph not found", http.StatusNotFound)
			return
		}
		cur.Name, cur.Description, cur.Instructions, cur.Tools, cur.TextModel, cur.LiveModel, cur.GraphID = in.Name, in.Description, in.Instructions, in.Tools, in.TextModel, in.LiveModel, in.GraphID
		out, err := st.UpdateAgent(store.WithChange(r.Context(), store.Change{By: c.UserID, Note: body.Note}), cur)
		if err != nil {
			agentErr(w, err)
			return
		}
		audit(r.Context(), st, c, "agent.update", out.ID, map[string]string{"name": out.Name, "graph_id": out.GraphID, "tools": strings.Join(out.Tools, " ")})
		writeJSON(w, out)
	})

	setStatus := func(status string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c := need(w, r, authz.CapAgentsManage)
			if c == nil {
				return
			}
			if _, err := usable(r.Context(), c, r.PathValue("id")); err != nil {
				agentErr(w, err)
				return
			}
			out, err := st.SetAgentStatus(store.WithChange(r.Context(), store.Change{By: c.UserID}), r.PathValue("id"), status)
			if err != nil {
				agentErr(w, err)
				return
			}
			action := "agent.publish"
			if status != "published" {
				action = "agent.unpublish"
			}
			audit(r.Context(), st, c, action, out.ID, map[string]string{"name": out.Name})
			writeJSON(w, out)
		}
	}
	// An agent's saved versions: what changed, when, by whom. Managing agents is needed to read them, because a
	// version holds the whole definition including its instructions.
	mux.HandleFunc("GET /v1/agents/{id}/versions", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapAgentsManage)
		if c == nil {
			return
		}
		a, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			agentErr(w, err)
			return
		}
		vs, err := st.ListAgentVersions(r.Context(), c.OrgID, a.ID, 50)
		if err != nil {
			agentErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"versions": vs})
	})

	mux.HandleFunc("POST /v1/agents/{id}/publish", setStatus("published"))
	mux.HandleFunc("POST /v1/agents/{id}/unpublish", setStatus("draft"))

	mux.HandleFunc("DELETE /v1/agents/{id}", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapAgentsManage)
		if c == nil {
			return
		}
		gone, err := usable(r.Context(), c, r.PathValue("id"))
		if err != nil {
			agentErr(w, err)
			return
		}
		if err := st.DeleteAgent(r.Context(), r.PathValue("id")); err != nil {
			agentErr(w, err)
			return
		}
		audit(r.Context(), st, c, "agent.delete", gone.ID, map[string]string{"name": gone.Name})
		w.WriteHeader(http.StatusNoContent)
	})

	// Run history holds what colleagues asked, so only organisation admins read it.
	mux.HandleFunc("GET /v1/agent-runs", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapActivityView)
		if c == nil {
			return
		}
		agentID := r.URL.Query().Get("agent")
		if agentID != "" {
			if _, err := usable(r.Context(), c, agentID); err != nil {
				agentErr(w, err)
				return
			}
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		runs, err := st.ListRuns(r.Context(), c.OrgID, agentID, limit)
		if err != nil {
			agentErr(w, err)
			return
		}
		writeJSON(w, map[string]any{"runs": runs})
	})

	// Audit export: an admin downloads their organisation's runs as CSV for a date range (default: last 30 days).
	// Cells that start with = + - @ are prefixed so a spreadsheet will not run them as formulas.
	mux.HandleFunc("GET /v1/agent-runs/export", func(w http.ResponseWriter, r *http.Request) {
		c := need(w, r, authz.CapRunsExport)
		if c == nil {
			return
		}
		to := time.Now().UTC().Add(time.Minute)
		from := to.AddDate(0, 0, -30)
		if v := r.URL.Query().Get("from"); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				http.Error(w, "from must be YYYY-MM-DD", http.StatusBadRequest)
				return
			}
			from = t
		}
		if v := r.URL.Query().Get("to"); v != "" {
			t, err := time.Parse("2006-01-02", v)
			if err != nil {
				http.Error(w, "to must be YYYY-MM-DD", http.StatusBadRequest)
				return
			}
			to = t.AddDate(0, 0, 1)
		}
		runs, err := st.ExportRuns(r.Context(), c.OrgID, from, to, 10000)
		if err != nil {
			agentErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="agent-runs.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"time", "agent", "user", "channel", "intent", "outcome", "latency_ms", "tools", "question", "answer"})
		for _, x := range runs {
			_ = cw.Write([]string{x.CreatedAt.UTC().Format(time.RFC3339), csvSafe(x.AgentName), csvSafe(x.UserID), x.Channel, x.Intent, x.Outcome, strconv.Itoa(x.LatencyMS), strings.Join(x.ToolsUsed, " "), csvSafe(x.Question), csvSafe(x.Answer)})
		}
		cw.Flush()
	})

	// The voice service reports each turn here with the internal service token. A run is only stored against an agent of the same organisation.
	mux.HandleFunc("POST /v1/internal/agent-runs", func(w http.ResponseWriter, r *http.Request) {
		svc := env("RIPPLEOPS_SERVICE_TOKEN", "")
		if svc == "" || !authz.Equal(r.Header.Get(authz.HeaderServiceToken), svc) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var run store.AgentRun
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<17)).Decode(&run); err != nil || run.OrgID == "" {
			http.Error(w, "invalid run", http.StatusBadRequest)
			return
		}
		if run.GraphID == "" || !authz.ValidGraphID(run.GraphID) {
			run.GraphID = authz.DefaultGraphID
		}
		// Defence in depth: the voice service redacts too, but history must never hold these values.
		run.Question, _ = redact.Text(run.Question)
		run.Answer, _ = redact.Text(run.Answer)
		if len(run.Trace) > 0 {
			t, _ := redact.Text(string(run.Trace))
			run.Trace = json.RawMessage(t)
		}
		if run.AgentID != "" {
			a, err := st.GetAgent(r.Context(), run.AgentID)
			if err != nil || a.OrgID != run.OrgID {
				http.Error(w, "agent not found", http.StatusNotFound)
				return
			}
		}
		if err := st.RecordRun(r.Context(), run); err != nil {
			http.Error(w, "could not record run", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
}

// csvSafe stops a spreadsheet treating a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
