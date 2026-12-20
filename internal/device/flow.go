// Package device implements the OAuth 2.0 Device Authorization Grant against
// the inlinr server (same flow as GitHub's CLI login).
package device

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/inlinrhq/inlinr-cli/internal/api"
)

type InitRequest struct {
	ClientName string `json:"client_name"`
	Editor     string `json:"editor"`
	Platform   string `json:"platform"`
}

type InitResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	Device      struct {
		ID         string `json:"id"`
		Editor     string `json:"editor"`
		ClientName string `json:"clientName"`
		Platform   string `json:"platform"`
	} `json:"device"`
	User struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
		Plan  string `json:"plan"`
	} `json:"user"`
}

var ErrPending = errors.New("authorization_pending")

// client bounds each call: a server that hangs used to keep activate
// waiting forever, past the code's own expiry.
var client = &http.Client{Timeout: 30 * time.Second}

// ErrExpired: the code ran out, or the server no longer knows it, before
// anyone approved it. The person walked away from the browser; nothing
// failed.
var ErrExpired = errors.New("device code expired before it was approved")

// Init calls POST /api/auth/device and returns the codes needed to display to
// the user + poll on.
func Init(ctx context.Context, baseURL string, req InitRequest) (*InitResponse, error) {
	body, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/auth/device", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError("device init", resp.StatusCode, "")
	}
	var out InitResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Poll calls POST /api/auth/device/token once. Returns ErrPending if the user
// hasn't approved yet; the caller should sleep `interval` seconds and retry.
func Poll(ctx context.Context, baseURL, deviceCode string) (*TokenResponse, error) {
	body, _ := json.Marshal(map[string]string{"device_code": deviceCode})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/auth/device/token", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var parsed struct {
		Error string `json:"error"`
		TokenResponse
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		// A page that is not ours (a proxy's 502, a firewall's 403): its
		// status says more than the JSON error would.
		if resp.StatusCode != http.StatusOK {
			return nil, statusError("device token", resp.StatusCode, "")
		}
		return nil, err
	}
	if resp.StatusCode == http.StatusOK && parsed.AccessToken != "" {
		return &parsed.TokenResponse, nil
	}
	switch parsed.Error {
	case "authorization_pending":
		return nil, ErrPending
	case "expired_token":
		return nil, ErrExpired
	case "invalid_grant":
		// No such code. Before the deadline that is never "nobody approved":
		// the code was already used (an approval whose answer was lost to a
		// 502, the poll then waiting through it) or a bug. Worth reporting.
		return nil, errors.New("device token: the code was already used or is unknown")
	}
	return nil, statusError("device token", resp.StatusCode, parsed.Error)
}

// PollUntil loops Poll until the user approves, expires, or ctx is cancelled.
func PollUntil(ctx context.Context, baseURL, deviceCode string, interval, expiresIn int) (*TokenResponse, error) {
	deadline := time.Now().Add(time.Duration(expiresIn) * time.Second)
	for time.Now().Before(deadline) {
		tr, err := Poll(ctx, baseURL, deviceCode)
		if err == nil {
			return tr, nil
		}
		// A deploy, a rate limit or a network blip while the person is in
		// the browser: the next poll will tell. Giving up there lost an
		// approval made a second later, and reported nothing.
		if !errors.Is(err, ErrPending) && !retryable(err) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(interval) * time.Second):
		}
	}
	return nil, ErrExpired
}

// retryable: an error the next poll may not see.
func retryable(err error) bool {
	if errors.Is(err, api.ErrTransient) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// passing: a rate limit or the server's own trouble, gone by the next try.
func passing(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500
}

// statusError wraps api.ErrTransient for a passing answer, which
// internal/report never sends: the server sees its own 5xx.
func statusError(what string, code int, detail string) error {
	msg := fmt.Sprintf("%s: HTTP %d", what, code)
	if detail != "" {
		msg += " " + detail
	}
	if passing(code) {
		return fmt.Errorf("%s: %w", msg, api.ErrTransient)
	}
	return errors.New(msg)
}
