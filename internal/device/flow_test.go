package device

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/inlinrhq/inlinr-cli/internal/api"
)

func answer(status int, body string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
}

func TestPollMapsTheServerAnswers(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"pending", 400, `{"error":"authorization_pending"}`, ErrPending},
		{"expired", 400, `{"error":"expired_token"}`, ErrExpired},
		{"gone after the daily cleanup", 400, `{"error":"invalid_grant"}`, ErrExpired},
		{"server trouble with a JSON body", 503, `{"error":"unavailable"}`, api.ErrTransient},
		{"server trouble with an HTML page", 502, `<html>bad gateway</html>`, api.ErrTransient},
		{"rate limited", 429, `{"error":"rate_limited"}`, api.ErrTransient},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := answer(c.status, c.body)
			defer srv.Close()
			_, err := Poll(context.Background(), srv.URL, "dc")
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestPollKeepsAnUnknownRefusalAsAFailure(t *testing.T) {
	srv := answer(400, `{"error":"invalid_request"}`)
	defer srv.Close()
	_, err := Poll(context.Background(), srv.URL, "dc")
	if err == nil || errors.Is(err, ErrExpired) || errors.Is(err, api.ErrTransient) {
		t.Fatalf("got %v, want a plain failure", err)
	}
}

func TestInitMarksServerTroubleAsPassing(t *testing.T) {
	srv := answer(500, "")
	defer srv.Close()
	_, err := Init(context.Background(), srv.URL, InitRequest{})
	if !errors.Is(err, api.ErrTransient) {
		t.Fatalf("got %v, want api.ErrTransient", err)
	}
	srv404 := answer(404, "")
	defer srv404.Close()
	_, err = Init(context.Background(), srv404.URL, InitRequest{})
	if err == nil || errors.Is(err, api.ErrTransient) {
		t.Fatalf("got %v, want a plain failure", err)
	}
}

func TestPollUntilEndsExpiredWhenNobodyApproves(t *testing.T) {
	srv := answer(400, `{"error":"authorization_pending"}`)
	defer srv.Close()
	_, err := PollUntil(context.Background(), srv.URL, "dc", 0, 0)
	if !errors.Is(err, ErrExpired) {
		t.Fatalf("got %v, want ErrExpired", err)
	}
}
