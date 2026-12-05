package loader

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// QueryEmbedder turns a search question into a vector with the same model that embedded the documents.
type QueryEmbedder interface {
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

// RemoteEmbedder asks the ingest service's /v1/embed, which runs the local model (no language model, no API). Search
// must use the documents' model for the query too, or the similarity scores mean nothing.
type RemoteEmbedder struct {
	URL          string
	ServiceToken string
	Timeout      time.Duration
	HTTP         *http.Client
}

func (e *RemoteEmbedder) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	timeout := e.Timeout
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"texts": []string{text}, "kind": "query"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(e.URL, "/"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if e.ServiceToken != "" {
		req.Header.Set("X-RippleOps-Service-Token", e.ServiceToken)
	}
	client := e.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embed: status %d", resp.StatusCode)
	}
	var out struct {
		Vectors [][]float32 `json:"vectors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("embed: %w", err)
	}
	if len(out.Vectors) != 1 || len(out.Vectors[0]) == 0 {
		return nil, fmt.Errorf("embed: no vector")
	}
	return out.Vectors[0], nil
}
