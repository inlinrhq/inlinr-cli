package gitctx

import (
	"regexp"
	"strings"
)

// MaxRange bounds what WithoutRangeSecrets reads: no real range is longer, and
// it returns nothing for one that is.
const MaxRange = 2000

var (
	// `name:rest@x` in one of these is a specifier, never `user:password@host`.
	notAUser = regexp.MustCompile(`(?i)^(?:npm|jsr|patch|workspace|catalog|file|link|portal):`)
	// npm takes a sign-in in its shortcuts too: `github:me:token@acme/lib`.
	shortcutUser = regexp.MustCompile(`(?i)^((?:github|gitlab|bitbucket|gist):)[^/#]*@`)
	// Schemes that need no user: one written there can only be a token.
	noUser     = regexp.MustCompile(`(?i)(?:https?|ftps?|\bgit)$`)
	rangeParam = regexp.MustCompile(`[?&;#][^?&;#=]*=[^?&;#\s]*`)
	secretName = regexp.MustCompile(`(?i)^pat$|token|secret|pass|pwd|auth|key|sig|jwt|cred`)
	strayMark  = regexp.MustCompile(`[?#]+([#\s]|$)`)
	// Tokens with a shape of their own, wherever they stand (a path, a tag).
	knownToken  = regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|glpat-[\w-]{20,}|npm_[A-Za-z0-9]{30,}`)
	dottedUser  = regexp.MustCompile(`^[^:]*\.`)
	passwordEnd = regexp.MustCompile(`[^/]@`)
	escape      = regexp.MustCompile(`(?i)%(?:3A|2F|40|23|25)`)
)

var escapes = map[string]string{"%3A": ":", "%2F": "/", "%40": "@", "%23": "#", "%25": "%"}

// WithoutRangeSecrets returns a dependency's range without what signs in to
// its address, everything else kept as written. A private package is often
// declared with its token (`git+https://ghp_…@github.com/acme/lib.git#v2`).
// inlinr.com applies the same rule (`src/lib/deps/range-secrets.ts` in
// inlinr-web).
//
// It differs from WithoutCredentials, made for git remotes: what follows a
// `#` is the branch, tag or commit installed, so it stays; a range can hold
// several addresses; and Yarn writes the one inside a `patch:` range
// URL-encoded, once per patch. When that one holds a secret, the range is
// returned decoded.
//
// Not covered: a token of no known shape in the path, or alone as the user of
// an ssh address.
func WithoutRangeSecrets(rng string) string {
	if len(rng) > MaxRange {
		return ""
	}
	out := cleanRange(rng)
	text := out
	for range 3 {
		plain := escape.ReplaceAllStringFunc(text, func(code string) string {
			return escapes[strings.ToUpper(code)]
		})
		if plain == text {
			break
		}
		if text = cleanRange(plain); text != plain {
			out = text
		}
	}
	return knownToken.ReplaceAllString(out, "<token>")
}

func cleanRange(rng string) string {
	if strings.HasPrefix(rng, "//") {
		return strings.TrimPrefix(cleanRange("https:"+rng), "https:")
	}
	if !strings.Contains(rng, "://") {
		if shortcutUser.MatchString(rng) {
			return shortcutUser.ReplaceAllString(rng, "$1")
		}
		if notAUser.MatchString(rng) {
			return rng
		}
		return WithoutCredentials(rng)
	}
	// More than one address when a mirror carries another in its path.
	parts := strings.Split(rng, "://")
	clean := []string{parts[0]}
	for i, part := range parts[1:] {
		clean = append(clean, withoutRangeParams(withoutUser(part, parts[i])))
	}
	return strings.Join(clean, "://")
}

// withoutUser takes what follows a `://` and returns it without its user.
func withoutUser(address, scheme string) string {
	authority := address
	if end := strings.IndexAny(address, "/?# \t\r\n"); end >= 0 {
		authority = address[:end]
	}
	if at := strings.LastIndex(authority, "@"); at >= 0 {
		user, _, hasPassword := strings.Cut(authority[:at], ":")
		host := address[at+1:]
		if user == "git" || (user != "" && !hasPassword && !noUser.MatchString(scheme)) {
			return user + "@" + host
		}
		return host
	}
	// A `/`, `?` or `#` left unescaped in a password ends the authority
	// early: what follows the colon is then no port, and the `@` is further
	// on (one right after a `/` is a scope, `/@acme/b`). With a dot before
	// the colon it may be a host (`github.com:acme/lib.git#ui@1.2.3`): not
	// past the `#`.
	if !notAPort.MatchString(authority) {
		return address
	}
	stop := " \t\r\n"
	if dottedUser.MatchString(authority) {
		stop += "#"
	}
	reach := address
	if end := strings.IndexAny(address, stop); end >= 0 {
		reach = address[:end]
	}
	if past := passwordEnd.FindStringIndex(reach); past != nil {
		return withoutUser(address[past[1]:], "https")
	}
	return address
}

func withoutRangeParams(tail string) string {
	removed := false
	kept := rangeParam.ReplaceAllStringFunc(tail, func(param string) string {
		name, _, _ := strings.Cut(param[1:], "=")
		if !secretName.MatchString(name) {
			return param
		}
		removed = true
		if param[0] == '?' || param[0] == '#' {
			return param[:1]
		}
		return ""
	})
	if !removed {
		return tail
	}
	kept = strings.NewReplacer("?&", "?", "?;", "?", "#&", "#", "#;", "#").Replace(kept)
	return strayMark.ReplaceAllString(kept, "$1")
}
