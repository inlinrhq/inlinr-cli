package main

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/inlinrhq/inlinr-cli/internal/release"
	"github.com/inlinrhq/inlinr-cli/internal/report"
)

func TestBusyGitHubIsNotReported(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		err := quietIfBusy(fmt.Errorf("check latest release: %w", release.CheckStatus(status, "x")))
		if report.Worth(err) {
			t.Errorf("HTTP %d would be reported: %v", status, err)
		}
	}
	// A release with no signature is a real problem: it stays reported.
	err := quietIfBusy(fmt.Errorf("not signed: %w", release.CheckStatus(http.StatusNotFound, "x")))
	if !report.Worth(err) {
		t.Errorf("HTTP 404 on the signature is not reported: %v", err)
	}
}
