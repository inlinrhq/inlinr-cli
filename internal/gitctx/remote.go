package gitctx

import (
	"regexp"
	"strings"
)

var (
	webScheme = regexp.MustCompile(`(?i)(https?|ftps?)$`)
	// `user:token@host.dev/a/b` or `user:token@host.dev:a/b`: no scheme.
	bareSecret = regexp.MustCompile(`^[^/\\@:\s]+:[^/\\@\s]+@([^/\\@:\s]+\.[^/\\@:\s]+[:/])`)
	// `private_token=…`, one parameter of a query.
	secretParam = regexp.MustCompile(`(?i)^[^=]*(?:token|secret|passw|pwd|auth|key|sig)[^=]*=`)
	// A colon followed by something other than a port, outside `[::1]`.
	notAPort = regexp.MustCompile(`^[^\[\]:]*:[0-9]*[^0-9]`)
	// Up to the last `@` that does not start a path segment.
	pastPassword = regexp.MustCompile(`(?s)^.*[^/]@`)
)

// WithoutCredentials returns a git remote without what signs in to it,
// everything else kept as written. Cloning with
// `https://me:ghp_…@host/a/b.git` leaves the token in the remote: it stays on
// this machine, out of the queue and of every request. inlinr.com applies the
// same rule (`src/lib/repo-identity.ts` in inlinr-web), so the project is the
// same.
//
//   - http(s) and ftp(s): the whole user part goes, since a token is often
//     the user name alone (`https://ghp_…@github.com/a/b`).
//   - Any other scheme keeps its user, needed to reach it (`ssh://git@host`,
//     `codecommit::eu-west-1://profile@repo`), and loses the password.
//   - A parameter named like a secret (`?private_token=…`) goes. The
//     rest of the query stays: it can name the repository (`?p=b.git`).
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
	// on (one right after a `/` is a scope in the path, `/@acme/b`).
	if !strings.Contains(authority, "@") && notAPort.MatchString(authority) {
		if m := pastPassword.FindString(rest); m != "" {
			authority = m
		}
	}
	at := strings.LastIndex(authority, "@")
	user := ""
	if at > 0 && !webScheme.MatchString(scheme) {
		user, _, _ = strings.Cut(authority[:at], ":")
	}
	if user != "" {
		user += "@"
	}
	return scheme + "://" + user + withoutSecretParams(rest[at+1:])
}

func withoutSecretParams(address string) string {
	before, tail, ok := strings.Cut(address, "?")
	if !ok {
		return address
	}
	query, fragment := tail, ""
	if i := strings.Index(tail, "#"); i >= 0 {
		query, fragment = tail[:i], tail[i:]
	}
	kept := []string{}
	for _, p := range strings.Split(query, "&") {
		if !secretParam.MatchString(p) {
			kept = append(kept, p)
		}
	}
	if len(kept) > 0 {
		before += "?" + strings.Join(kept, "&")
	}
	return before + fragment
}
