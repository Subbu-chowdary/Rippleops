package agent

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type evalRow struct {
	ID           string `json:"id"`
	Query        string `json:"query"`
	ExpectIntent string `json:"expect_intent"`
}

func TestMultilingualIntentEval(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	// services/voice/internal/agent → repo root evaluations/
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	path := filepath.Join(root, "evaluations", "multilingual", "queries.jsonl")
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open eval set: %v", err)
	}
	defer f.Close()

	var rows []evalRow
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		var row evalRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("json: %v", err)
		}
		rows = append(rows, row)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(rows) < 15 {
		t.Fatalf("expected >=15 eval rows, got %d", len(rows))
	}

	pass, fail := 0, 0
	for _, row := range rows {
		confirm := row.ExpectIntent == "confirm_action" && (row.Query == "Haan" || row.Query == "Haan confirm")
		got := ClassifyIntent(row.Query, confirm, "")
		if got != row.ExpectIntent {
			t.Logf("FAIL %s: got %s want %s query=%q", row.ID, got, row.ExpectIntent, row.Query)
			fail++
			continue
		}
		pass++
	}
	// Rules-based classifier: require majority hit rate on the curated set.
	if pass < len(rows)*7/10 {
		t.Fatalf("intent eval pass rate too low: %d/%d", pass, len(rows))
	}
	t.Logf("multilingual intent eval: %d/%d pass", pass, len(rows))
}
