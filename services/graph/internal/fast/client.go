// Package fast calls rippleops-fast (Rust) for hash embed + hybrid rank on the hot path.
package fast

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	BaseURL string
	Dims    int
	HTTP    *http.Client
}

func New(baseURL string, dims int) *Client {
	if dims <= 0 {
		dims = 768
	}
	return &Client{
		BaseURL: baseURL,
		Dims:    dims,
		HTTP:    &http.Client{Timeout: 200 * time.Millisecond},
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.BaseURL != ""
}

func (c *Client) HashEmbed(ctx context.Context, texts []string) ([][]float32, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("fast client disabled")
	}
	body, _ := json.Marshal(map[string]any{"texts": texts, "dims": c.Dims})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, trim(c.BaseURL)+"/v1/embed/hash", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed status %d", resp.StatusCode)
	}
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Embeddings, nil
}

type RankHit struct {
	Index int     `json:"index"`
	Score float32 `json:"score"`
}

func (c *Client) HybridRank(ctx context.Context, query string, texts []string, queryEmb []float32, chunkEmbs [][]float32, topK int) ([]RankHit, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("fast client disabled")
	}
	if topK <= 0 {
		topK = 5
	}
	payload := map[string]any{
		"query":  query,
		"texts":  texts,
		"top_k":  topK,
	}
	if len(queryEmb) > 0 {
		payload["query_embedding"] = queryEmb
	}
	if len(chunkEmbs) > 0 {
		payload["chunk_embeddings"] = chunkEmbs
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, trim(c.BaseURL)+"/v1/rank/hybrid", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rank status %d", resp.StatusCode)
	}
	var out struct {
		Hits []RankHit `json:"hits"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Hits, nil
}

func trim(u string) string {
	for len(u) > 0 && u[len(u)-1] == '/' {
		u = u[:len(u)-1]
	}
	return u
}
