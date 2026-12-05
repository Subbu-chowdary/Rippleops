package loader

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rippleops/rippleops/services/graph/internal/graph"
)

type fixedEmbed struct {
	v   []float32
	err error
	n   int
}

func (f *fixedEmbed) EmbedQuery(context.Context, string) ([]float32, error) {
	f.n++
	return f.v, f.err
}

// With local embeddings the question is embedded by the documents' model, so a chunk with no shared words can still
// rank first when its meaning is closest; when the embedder fails, search falls back to words, never to an error.
func TestTheQueryIsEmbeddedByTheDocumentsModel(t *testing.T) {
	ctx := context.Background()
	store := graph.NewMemoryStore("")
	if err := store.UpsertBatch(ctx, graph.IngestBatch{Chunks: []graph.ChunkEvidence{
		{ID: "near", DocID: "d", Text: "bearing replaced on the drive end", Embedding: []float32{1, 0, 0}},
		{ID: "far", DocID: "d", Text: "monsoon schedule for the canteen", Embedding: []float32{0, 1, 0}},
	}}); err != nil {
		t.Fatal(err)
	}
	emb := &fixedEmbed{v: []float32{0.9, 0.1, 0}}
	ld := &Loader{Embed: emb}
	got, err := ld.Retrieve(ctx, store, "org", "pump making a grinding sound", nil, 2)
	if err != nil || emb.n != 1 {
		t.Fatalf("retrieve: %v (embed calls %d)", err, emb.n)
	}
	if len(got.Chunks) == 0 || got.Chunks[0].ID != "near" {
		t.Fatalf("the semantically closest chunk should lead: %+v", got.Chunks)
	}

	down := &fixedEmbed{err: errors.New("ingest down")}
	ld = &Loader{Embed: down}
	got, err = ld.Retrieve(ctx, store, "org", "canteen schedule", nil, 2)
	if err != nil || len(got.Chunks) == 0 || got.Chunks[0].ID != "far" {
		t.Fatalf("a failed embed falls back to keywords: %+v %v", got.Chunks, err)
	}
}

func TestRemoteEmbedderSendsTheServiceTokenAndReadsTheVector(t *testing.T) {
	var tok string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok = r.Header.Get("X-RippleOps-Service-Token")
		var in struct {
			Texts []string `json:"texts"`
			Kind  string   `json:"kind"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if len(in.Texts) != 1 || in.Kind != "query" {
			http.Error(w, "bad", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"vectors": [][]float32{{0.5, 0.5}}})
	}))
	defer srv.Close()
	v, err := (&RemoteEmbedder{URL: srv.URL, ServiceToken: "svc"}).EmbedQuery(context.Background(), "q")
	if err != nil || len(v) != 2 || tok != "svc" {
		t.Fatalf("got %v %v token %q", v, err, tok)
	}
}
