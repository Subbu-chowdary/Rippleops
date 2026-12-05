package agentclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rippleops/rippleops/packages/go/authz"
	"github.com/rippleops/rippleops/packages/go/redact"
)

// ErrWorkflowNotAvailable means the workflow does not exist or the caller may not run it: the same answer on purpose.
var ErrWorkflowNotAvailable = fmt.Errorf("workflow not available")

// WorkflowPlan is what a run is held to: the definition and the store it works on.
type WorkflowPlan struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	GraphID    string          `json:"graph_id"`
	StoreKey   string          `json:"store_key"`
	Definition json.RawMessage `json:"definition"`
}

// WorkflowClient talks to the auth service about workflows.
type WorkflowClient struct {
	AuthURL      string
	ServiceToken string
	Client       *http.Client
}

func NewWorkflowClient(authURL, serviceToken string) *WorkflowClient {
	return &WorkflowClient{AuthURL: strings.TrimRight(authURL, "/"), ServiceToken: serviceToken, Client: &http.Client{Timeout: 4 * time.Second}}
}

// Plan fetches a workflow with the caller's own token, so "may this person run it" is decided where agents are
// decided: by the auth service. A workflow of another organisation, or one in a graph the caller cannot read, is the
// same answer as one that does not exist.
func (c *WorkflowClient) Plan(ctx context.Context, token, id string) (*WorkflowPlan, error) {
	if c == nil || c.AuthURL == "" {
		return nil, fmt.Errorf("workflows are not configured on this server")
	}
	if token == "" || id == "" {
		return nil, ErrWorkflowNotAvailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.AuthURL+"/v1/workflows/"+url.PathEscape(id)+"/plan", nil)
	if err != nil {
		return nil, ErrWorkflowNotAvailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach the workflow service: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrWorkflowNotAvailable
	case resp.StatusCode >= 300:
		return nil, fmt.Errorf("workflow service answered %d", resp.StatusCode)
	}
	var p WorkflowPlan
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<18)).Decode(&p); err != nil {
		return nil, fmt.Errorf("unreadable workflow: %w", err)
	}
	return &p, nil
}

// WorkflowRun is one execution, as reported to the auth service.
type WorkflowRun struct {
	WorkflowID string          `json:"workflow_id"`
	OrgID      string          `json:"org_id"`
	UserID     string          `json:"user_id,omitempty"`
	Status     string          `json:"status"`
	Message    string          `json:"message"`
	Inputs     json.RawMessage `json:"inputs"`
	Trace      json.RawMessage `json:"trace"`
	Proposals  []string        `json:"proposals"`
	DurationMS int             `json:"duration_ms"`
}

// RecordRun reports a run. It is synchronous (the person looks at the history right after) but never fails the
// run: a lost record is returned to the caller to log. Sensitive values are replaced first.
func (c *WorkflowClient) RecordRun(ctx context.Context, run WorkflowRun) error {
	if c == nil || c.AuthURL == "" || c.ServiceToken == "" || run.OrgID == "" {
		return nil
	}
	run.Message, _ = redact.Text(run.Message)
	if len(run.Inputs) > 0 {
		t, _ := redact.Text(string(run.Inputs))
		run.Inputs = json.RawMessage(t)
	}
	if len(run.Trace) > 0 {
		t, _ := redact.Text(string(run.Trace))
		run.Trace = json.RawMessage(t)
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.AuthURL+"/v1/internal/workflow-runs", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(authz.HeaderServiceToken, c.ServiceToken)
	resp, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("run not recorded: status %d", resp.StatusCode)
	}
	return nil
}
