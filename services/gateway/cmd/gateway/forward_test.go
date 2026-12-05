package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The ingest service reads exactly Content-Length bytes. A forwarded body must keep its length, or it arrives
// chunked and is read as empty (a connector created through the console lost its name, kind and folder).
func TestForwardKeepsTheBodyAndItsLength(t *testing.T) {
	var gotLen int64
	var gotTE []string
	var gotBody string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLen, gotTE = r.ContentLength, r.TransferEncoding
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
	}))
	defer up.Close()
	body := `{"app_id":"plant-documents","kind":"filesystem"}`
	req := httptest.NewRequest("POST", "/api/connectors", strings.NewReader(body))
	forward(httptest.NewRecorder(), req, up.URL+"/v1/connectors", "")
	if gotBody != body {
		t.Fatalf("body = %q", gotBody)
	}
	if gotLen != int64(len(body)) || len(gotTE) != 0 {
		t.Fatalf("the body must arrive with its length, not chunked: length=%d transfer-encoding=%v", gotLen, gotTE)
	}
}
