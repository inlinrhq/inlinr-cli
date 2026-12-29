package gitctx

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	// `name:rest@x` in one of these is a specifier, never `user:password@host`.
	notAUser = regexp.MustCompile(`(?i)^(?:npm|jsr|patch|workspace|catalog|file|link|portal):`)
	// npm takes a sign-in in its shortcuts too: `github:me:token@acme/lib`.
	shortcutUser = regexp.MustCompile(`(?i)^((?:github|gitlab|bitbucket|gist):)[^/#]*@`)
	// `ss@host/a`: the end of a password that held a `#`, not a tag.
	restOfPassword = regexp.MustCompile(`[^/]@[^/]*/`)
)

// WithoutRangeSecrets returns a dependency's range without what signs in to
// its address, everything else kept as written. A private package is often
// declared with its token (`git+https://ghp_…@github.com/acme/lib.git#v2`).
// inlinr.com applies the same rule (`src/lib/deps/range-secrets.ts` in
// inlinr-web).
//
// WithoutCredentials does the work, except that here what follows a `#` is
// the branch, tag or commit installed: it stays. Yarn writes an address
// inside a `patch:` range URL-encoded: when it holds a secret, the range is
// returned decoded.
func WithoutRangeSecrets(rng string) string {
	once := cleanRange(rng)
	plain, err := url.PathUnescape(once)
	if err != nil || plain == once {
		return once
	}
	if twice := cleanRange(plain); twice != plain {
		return twice
	}
	return once
}

func cleanRange(rng string) string {
	if !strings.Contains(rng, "://") {
		if shortcutUser.MatchString(rng) {
			return shortcutUser.ReplaceAllString(rng, "$1")
		}
		if notAUser.MatchString(rng) {
			return rng
		}
		return WithoutCredentials(rng)
	}
	address, _, _ := strings.Cut(WithoutCredentials(rng), "#")
	_, ref, ok := strings.Cut(rng, "#")
	if !ok || restOfPassword.MatchString(ref) {
		return address
	}
	ref = strings.TrimPrefix(secretParam.ReplaceAllString("&"+ref, ""), "&")
	if ref == "" {
		return address
	}
	return address + "#" + ref
}
