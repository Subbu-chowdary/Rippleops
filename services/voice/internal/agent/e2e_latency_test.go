package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// E2E: user question → graph retrieve → agent response with evidence context.
func TestE2EQuestionToAgentContextLatency(t *testing.T) {
	t.Setenv("RIPPLEOPS_VOICE_LLM_SPEAK", "off")
	t.Setenv("RIPPLEOPS_SEARCH_TIMEOUT_MS", "2000")

	var searchHits atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/search", func(w http.ResponseWriter, r *http.Request) {
		searchHits.Add(1)
		// Simulate a realistic local graph hybrid latency (~0.5–2ms work + encode)
		time.Sleep(500 * time.Microsecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"query": "pressure", "cache_hit": false, "ranker": "builtin",
			"embed_ms": 1, "rank_ms": 2,
			"chunks": []map[string]any{{
				"id": "c1", "text": "Replaced discharge valve seal on LINE3-COMP", "doc_id": "sop-1", "page": 4,
			}, {
				"id": "c2", "text": "SEAL-DV-22 stocked in bin B-14 qty 3", "doc_id": "inv-1", "page": 1,
			}},
			"graph_path": []string{"Machine:LINE3-COMP", "Ticket:MT-1042", "Part:SEAL-DV-22"},
			"ticket_ids": []string{"MT-1042"},
			"part_codes": []string{"SEAL-DV-22"},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	r := &Runner{GraphURL: srv.URL, ActionsURL: srv.URL, Mode: "text_turn", HTTP: srv.Client()}
	q := TurnRequest{
		Text: "Line 3 compressor lo pressure drop vastundi", Language: "te-IN",
		OrgID: "org-demo", StoreKey: "store-demo", TraceID: "e2e-latency",
	}

	const warm = 5
	const N = 50
	for i := 0; i < warm; i++ {
		if _, err := r.Handle(q); err != nil {
			t.Fatal(err)
		}
	}

	var sum, min, max int64
	min = 1 << 62
	var sumIntent, sumRetrieve, sumSpeak int64
	for i := 0; i < N; i++ {
		out, err := r.Handle(q)
		if err != nil {
			t.Fatal(err)
		}
		if out.Intent != "search_knowledge" || out.SpokenText == "" || out.Evidence == nil {
			t.Fatalf("bad out %#v", out)
		}
		sum += out.LatencyMS
		sumIntent += out.IntentMS
		sumRetrieve += out.RetrieveMS
		sumSpeak += out.SpeakMS
		if out.LatencyMS < min {
			min = out.LatencyMS
		}
		if out.LatencyMS > max {
			max = out.LatencyMS
		}
	}

	// Wall clock of full Handle loop (includes instrumentation floors)
	start := time.Now()
	for i := 0; i < N; i++ {
		if _, err := r.Handle(q); err != nil {
			t.Fatal(err)
		}
	}
	wall := time.Since(start)

	t.Logf("E2E ask→graph→agent+context (template speak, httptest graph ~0.5ms sim)")
	t.Logf("  reported latency_ms: avg=%.2f min=%d max=%d  (n=%d)", float64(sum)/float64(N), min, max, N)
	t.Logf("  breakdown avg: intent_ms=%.2f retrieve_ms=%.2f speak_ms=%.2f",
		float64(sumIntent)/float64(N), float64(sumRetrieve)/float64(N), float64(sumSpeak)/float64(N))
	t.Logf("  wall avg Handle: %s  (%.0f turns/s)", wall/N, float64(N)/wall.Seconds())
	t.Logf("  graph search calls: %d", searchHits.Load())
}
