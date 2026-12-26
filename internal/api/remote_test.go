package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/inlinrhq/inlinr-cli/internal/heartbeat"
)

func TestSendHeartbeatsLeavesTheTokenOut(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"responses":[],"accepted":1}`))
	}))
	defer srv.Close()

	beats := []heartbeat.Heartbeat{{
		Entity:           "a.go",
		ProjectGitRemote: "https://me:s3cret@github.com/acme/app.git",
	}}
	if _, err := New(srv.URL, "in_d_x", "test").SendHeartbeats(context.Background(), beats); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "s3cret") || !strings.Contains(body, "https://github.com/acme/app.git") {
		t.Errorf("sent %s", body)
	}
}
