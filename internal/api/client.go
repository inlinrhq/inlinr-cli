// Package api wraps the inlinr HTTP ingest endpoint.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/inlinrhq/inlinr-cli/internal/commits"
	"github.com/inlinrhq/inlinr-cli/internal/gitctx"
	"github.com/inlinrhq/inlinr-cli/internal/heartbeat"
)

// Sentinel errors returned by SendHeartbeats. Callers use these to decide
// whether to discard (ErrBadRequest), stop (ErrAuth), or requeue (ErrTransient).
var (
	ErrAuth       = errors.New("unauthorized")
	ErrBadRequest = errors.New("bad request")
	ErrTransient  = errors.New("transient server error")
)

type Client struct {
	BaseURL     string
	DeviceToken string
	UserAgent   string
	HTTP        *http.Client
}

func New(baseURL, deviceToken, userAgent string) *Client {
	return &Client{
		BaseURL:     baseURL,
		DeviceToken: deviceToken,
		UserAgent:   userAgent,
		HTTP:        &http.Client{Timeout: 20 * time.Second},
	}
}

// BulkResponse mirrors the server's per-beat status array:
//
//	{ "responses": [[{"id":"hb_0"}, 201], ...], "accepted": N }
type BulkResponse struct {
	Responses [][]json.RawMessage `json:"responses"`
	Accepted  int                 `json:"accepted"`
}

// RevokeDevice POSTs /api/auth/device/revoke. The server sets the Device's
// revokedAt, invalidating the token. Returns nil on 204, else an error.
func (c *Client) RevokeDevice(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/auth/device/revoke", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent, http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		return ErrAuth
	default:
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%w: HTTP %d %s", ErrTransient, resp.StatusCode, string(body))
	}
}

// CheckToken asks GET /api/v1/me/today, the smallest call a device token
// can make, and reads nothing from it: nil when the token works, ErrAuth when
// inlinr.com refuses it (the device was revoked), ErrTransient otherwise.
func (c *Client) CheckToken(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/v1/me/today", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	switch {
	case resp.StatusCode == http.StatusOK:
		return nil
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrAuth
	default:
		return fmt.Errorf("%w: HTTP %d", ErrTransient, resp.StatusCode)
	}
}

// SendHeartbeats POSTs a batch to /api/v1/heartbeats. Returns the parsed
// response on success, or one of the sentinel errors above.
func (c *Client) SendHeartbeats(ctx context.Context, beats []heartbeat.Heartbeat) (*BulkResponse, error) {
	// A beat queued by an older version can still hold a remote's token.
	for i := range beats {
		beats[i].ProjectGitRemote = gitctx.WithoutCredentials(beats[i].ProjectGitRemote)
	}
	body, err := json.Marshal(beats)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/heartbeats", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	switch {
	case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusAccepted:
		var r BulkResponse
		if err := json.Unmarshal(respBody, &r); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}
		return &r, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrAuth
	case resp.StatusCode == http.StatusBadRequest:
		return nil, fmt.Errorf("%w: %s", ErrBadRequest, string(respBody))
	default:
		return nil, fmt.Errorf("%w: HTTP %d %s", ErrTransient, resp.StatusCode, string(respBody))
	}
}

// CommitPayload is the body of POST /api/v1/commits.
type CommitPayload struct {
	ProjectGitRemote string           `json:"project_git_remote"`
	Commits          []commits.Commit `json:"commits"`
}

// CommitResponse reports what the server did with them.
type CommitResponse struct {
	Accepted   int    `json:"accepted"`
	Backfilled int    `json:"backfilled"`
	Reason     string `json:"reason,omitempty"`
}

// SendCommits posts local git line counts.
//
// These fill in what the GitHub push webhook cannot: its payload carries file
// names, never diff stats, so webhook-created rows have zero lines until this
// arrives. Only counts are sent — never paths, never content.
func (c *Client) SendCommits(ctx context.Context, remote string, list []commits.Commit) (*CommitResponse, error) {
	body, err := json.Marshal(CommitPayload{ProjectGitRemote: remote, Commits: list})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/commits", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 500 {
		// Transient so the caller can retry; a 4xx is our bug or a bad token and
		// retrying it just burns requests.
		return nil, fmt.Errorf("%w: commits returned %d", ErrTransient, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("commits returned %d: %s", resp.StatusCode, string(respBody))
	}
	var out CommitResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return nil, fmt.Errorf("decode commits response: %w", err)
	}
	return &out, nil
}

// DepsStatus is the answer of GET /api/v1/deps/status.
type DepsStatus struct {
	// Wanted: the owner follows this project's dependencies and the server
	// wants a fresh read. False for every project not followed.
	Wanted bool `json:"wanted"`
	// CheckAfter: seconds before asking about this repository again.
	CheckAfter int `json:"check_after"`
}

// GetDepsStatus asks whether to send this repository's manifests.
func (c *Client) GetDepsStatus(ctx context.Context, remote string) (*DepsStatus, error) {
	u := c.BaseURL + "/api/v1/deps/status?project_git_remote=" + url.QueryEscape(remote)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	switch {
	case resp.StatusCode == http.StatusOK:
		var s DepsStatus
		if err := json.Unmarshal(body, &s); err != nil {
			return nil, fmt.Errorf("decode deps status: %w", err)
		}
		return &s, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrAuth
	case resp.StatusCode >= 500:
		return nil, fmt.Errorf("%w: deps status returned %d", ErrTransient, resp.StatusCode)
	default:
		return nil, fmt.Errorf("deps status returned %d: %s", resp.StatusCode, string(body))
	}
}

// SendManifests posts a repository's manifests (see internal/deps).
func (c *Client) SendManifests(ctx context.Context, upload any) error {
	body, err := json.Marshal(upload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/deps/manifests", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.DeviceToken)
	req.Header.Set("User-Agent", c.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTransient, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	switch {
	case resp.StatusCode == http.StatusOK:
		return nil
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrAuth
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: manifests returned %d", ErrTransient, resp.StatusCode)
	default:
		return fmt.Errorf("manifests returned %d: %s", resp.StatusCode, string(respBody))
	}
}
