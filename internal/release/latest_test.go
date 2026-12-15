package release

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv.URL + "/inlinrhq/inlinr-cli/releases/latest"
}

func redirectTo(location string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, location, http.StatusFound)
	}
}

func TestLatestTagReadsTheRedirect(t *testing.T) {
	followed := false
	mux := http.NewServeMux()
	mux.HandleFunc("/inlinrhq/inlinr-cli/releases/latest", redirectTo("/inlinrhq/inlinr-cli/releases/tag/v0.8.1"))
	mux.HandleFunc("/inlinrhq/inlinr-cli/releases/tag/", func(http.ResponseWriter, *http.Request) { followed = true })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tag, err := LatestTag(context.Background(), nil, srv.URL+"/inlinrhq/inlinr-cli/releases/latest", "inlinr-cli/test")
	if err != nil {
		t.Fatal(err)
	}
	if tag != "v0.8.1" {
		t.Fatalf("got %q", tag)
	}
	if followed {
		t.Fatal("the redirect was followed")
	}
}

func TestLatestTagRefusesWhatIsNotAReleaseTag(t *testing.T) {
	for _, location := range []string{
		"https://github.com/inlinrhq/inlinr-cli/releases", // no release yet
		"https://github.com/inlinrhq/inlinr-cli/releases/tag/v1.2.3%2F..%2Fx",
		"https://github.com/inlinrhq/inlinr-cli/releases/tag/nightly",
		"https://github.com/inlinrhq/inlinr-cli/releases/tag/",
	} {
		if tag, err := LatestTag(context.Background(), nil, serve(t, redirectTo(location)), "t"); err == nil {
			t.Errorf("%s: got %q, want an error", location, tag)
		}
	}
}

func TestLatestTagRateLimitIsBusy(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusBadGateway} {
		url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		_, err := LatestTag(context.Background(), nil, url, "t")
		if !errors.Is(err, ErrBusy) {
			t.Errorf("HTTP %d: got %v, want ErrBusy", status, err)
		}
	}
	url := serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	if _, err := LatestTag(context.Background(), nil, url, "t"); err == nil || errors.Is(err, ErrBusy) {
		t.Errorf("HTTP 404: got %v, want an error that is not ErrBusy", err)
	}
	url = serve(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	if _, err := LatestTag(context.Background(), nil, url, "t"); err == nil || errors.Is(err, ErrBusy) {
		t.Errorf("HTTP 200: got %v, want an error that is not ErrBusy", err)
	}
}

func TestLatestTagRedirectElsewhereIsBusyAndNamesOnlyTheHost(t *testing.T) {
	url := serve(t, redirectTo("http://portal.example/login?user=jdoe"))
	_, err := LatestTag(context.Background(), nil, url, "t")
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
	if strings.Contains(err.Error(), "jdoe") {
		t.Fatalf("the query reached the error: %v", err)
	}
}

func TestOlder(t *testing.T) {
	cases := []struct {
		tag, current string
		want         bool
	}{
		{"v0.7.0", "0.8.0", true},
		{"v0.8.0", "v0.8.0", false},
		{"v0.8.1", "0.8.0", false},
		{"v0.10.0", "0.9.0", false},
		{"v0.0.1", "dev", false},
	}
	for _, c := range cases {
		if got := Older(c.tag, c.current); got != c.want {
			t.Errorf("Older(%q, %q) = %v", c.tag, c.current, got)
		}
	}
}
