package gitctx

import (
	"regexp"
	"strings"
)

var (
	webScheme = regexp.MustCompile(`(?i)(https?|ftps?)$`)
	// `user:token@host/a/b` or `user:token@host:a/b`: no scheme, a secret.
	bareSecret = regexp.MustCompile(`^[^/\\@:\s.]+:[^/\\@\s]+@([^/\\@\s]+[:/])`)
	// A colon followed by something other than a port, outside `[::1]`.
	notAPort = regexp.MustCompile(`^[^\[\]:]*:[^0-9]`)
)

// WithoutCredentials returns a git remote without what signs in to it,
// everything else kept as written. Cloning with
// `https://me:ghp_…@host/a/b.git` leaves the token in the remote: it stays on
// this machine, out of the queue and of every request. inlinr.com applies the
// same rule (`src/lib/repo-identity.ts` in inlinr-web), so the project is the
// same.
//
//   - http(s) and ftp(s): the whole user part goes, since a token is often
//     the user name alone (`https://ghp_…@github.com/a/b`), and so does the
//     query (`?private_token=…`), which names no repository.
//   - Any other scheme keeps its user, needed to reach it (`ssh://git@host`,
//     `codecommit::eu-west-1://profile@repo`), and loses the password.
//   - `git@host:a/b` holds no secret; `user:token@host/a/b`, a web address
//     without its scheme, does.
func WithoutCredentials(remote string) string {
	s := strings.TrimSpace(remote)
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		return bareSecret.ReplaceAllString(s, "$1")
	}
	authority := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		authority = rest[:end]
	}
	// A `/`, `?` or `#` left unescaped in a password ends the authority
	// early: what follows the colon is then no port, and the `@` is further
	// on.
	if !strings.Contains(authority, "@") && notAPort.MatchString(authority) {
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			authority = rest[:at+1]
		}
	}
	at := strings.LastIndex(authority, "@")
	address := rest[at+1:]
	if webScheme.MatchString(scheme) {
		if end := strings.IndexAny(address, "?#"); end >= 0 {
			address = address[:end]
		}
		return scheme + "://" + address
	}
	user := ""
	if at > 0 {
		user, _, _ = strings.Cut(authority[:at], ":")
	}
	if user != "" {
		user += "@"
	}
	return scheme + "://" + user + address
}
