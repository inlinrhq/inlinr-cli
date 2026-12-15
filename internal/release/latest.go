package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// LatestURL is GitHub's page for the newest release. It answers with a
// redirect to that release's tag page, which names the version. The REST
// API (api.github.com) used to be read instead, but without a token it
// allows 60 calls an hour per address: behind an office or a VPN address
// shared with other GitHub users, every `inlinr upgrade` failed with 403.
const LatestURL = "https://github.com/inlinrhq/inlinr-cli/releases/latest"

// ErrBusy means GitHub refused or failed the request for a reason of its
// own (a rate limit, an outage), or something on the network answered in
// its place: nothing is wrong with the CLI, the next run will try again.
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
	if want, err := url.Parse(latestURL); err == nil && location.Host != want.Host {
		// A captive portal or a proxy answered, not GitHub: the network's
		// doing. Its URL can carry who the user is, so only the host is named.
		return "", fmt.Errorf("%w: redirected to %s", ErrBusy, location.Host)
	}
	return tagFromLocation(location)
}

// tagFromLocation takes the tag from ".../releases/tag/v0.8.0". A
// repository with no release redirects to ".../releases" instead.
func tagFromLocation(location *url.URL) (string, error) {
	path := strings.TrimSuffix(location.Path, "/")
	i := strings.LastIndex(path, "/releases/tag/")
	if i < 0 {
		return "", fmt.Errorf("no release tag in %s%s", location.Host, path)
	}
	tag, err := url.PathUnescape(path[i+len("/releases/tag/"):])
	if err != nil || !tagPattern.MatchString(tag) {
		return "", fmt.Errorf("unexpected release tag in %s%s", location.Host, path)
	}
	return tag, nil
}

// Older says whether tag ("v0.7.0") is an earlier version than current
// ("v0.8.0" or "0.8.0"). A current version that does not parse (a "dev"
// build) is never newer.
func Older(tag, current string) bool {
	a, okA := parseVersion(tag)
	b, okB := parseVersion(current)
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if !tagPattern.MatchString("v" + v) {
		return out, false
	}
	for i, part := range strings.SplitN(v, ".", 3) {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
