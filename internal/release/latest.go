package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// LatestURL is GitHub's page for the newest release. It answers with a
// redirect to that release's tag page, which names the version. The REST
// API (api.github.com) used to be read instead, but without a token it
// allows 60 calls an hour per address: behind an office or a VPN address
// shared with other GitHub users, every `inlinr upgrade` failed with 403.
const LatestURL = "https://github.com/inlinrhq/inlinr-cli/releases/latest"

// ErrBusy means GitHub refused or failed the request for a reason of its
// own (a rate limit, an outage): nothing is wrong with the CLI, the next
// run will try again.
var ErrBusy = errors.New("GitHub is busy")

// tagPattern is the only shape a release tag takes (release.yml tags
// vX.Y.Z), and the tag goes into download URLs: anything else is refused.
var tagPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// CheckStatus turns an answer from GitHub that is not 200 into an error,
// wrapping ErrBusy for a rate limit (403, 429) or a server error.
func CheckStatus(status int, what string) error {
	if status == http.StatusOK {
		return nil
	}
	if status == http.StatusForbidden || status == http.StatusTooManyRequests || status >= 500 {
		return fmt.Errorf("%w: HTTP %d for %s", ErrBusy, status, what)
	}
	return fmt.Errorf("HTTP %d for %s", status, what)
}

// LatestTag reads the newest release's tag ("v0.8.0") from where
// latestURL redirects. The redirect is not followed: its Location is all
// that is needed.
func LatestTag(ctx context.Context, client *http.Client, latestURL, userAgent string) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	noFollow := *client
	noFollow.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := noFollow.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		if err := CheckStatus(resp.StatusCode, latestURL); err != nil {
			return "", err
		}
		return "", fmt.Errorf("no redirect from %s", latestURL)
	}
	location, err := resp.Location()
	if err != nil {
		return "", fmt.Errorf("redirect from %s: %w", latestURL, err)
	}
	return tagFromLocation(location)
}

// tagFromLocation takes the tag from ".../releases/tag/v0.8.0". A
// repository with no release redirects to ".../releases" instead.
func tagFromLocation(location *url.URL) (string, error) {
	path := strings.TrimSuffix(location.Path, "/")
	i := strings.LastIndex(path, "/releases/tag/")
	if i < 0 {
		return "", fmt.Errorf("no release tag in %s", location)
	}
	tag, err := url.PathUnescape(path[i+len("/releases/tag/"):])
	if err != nil || !tagPattern.MatchString(tag) {
		return "", fmt.Errorf("unexpected release tag in %s", location)
	}
	return tag, nil
}
