package assistant

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	version := strings.Repeat("f", 64)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			_ = json.NewEncoder(w).Encode(map[string]string{"version": version})
		case "/v1/parse":
			_ = json.NewEncoder(w).Encode(Analysis{Schema: 1, Version: version, Confidence: 1, Actions: []Action{{Intent: "schedule", End: 6}}})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	client := Connect(0, path).(*Client)
	got, err := client.Health(t.Context())
	if err != nil || got != version {
		t.Fatal(got, err)
	}
	parsed, err := client.Parse(t.Context(), Request{Text: "завтра"})
	if err != nil || parsed.Version != got {
		t.Fatal(parsed, err)
	}
}
