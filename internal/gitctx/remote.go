package gitctx

import (
	"regexp"
	"strings"
)

var (
	webScheme = regexp.MustCompile(`(?i)(https?|ftps?)$`)
	// `user:token@host.dev/a/b` or `user:token@host.dev:a/b`: no scheme.
	bareSecret = regexp.MustCompile(`^[^/\\@:\s.]+:[^/\\@\s]+@([^/\\@:\s]+\.[^/\\@:\s]+[:/])`)
	// `?private_token=…`, one parameter of a query with its separator.
	secretParam = regexp.MustCompile(`(?i)[?&;](?:pat|[^?=&;]*(?:token|secret|pass|pwd|auth|key|sig|jwt|cred)[^?=&;]*)=[^&;]*`)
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
//     What follows a `#` in a web address never does, and goes.
//   - `git@host:a/b` holds no secret; `user:token@host/a/b`, a web address
//     without its scheme, does. A dot in that user reads as a host
//     (`git.corp.fr:me@corp.fr/b` is an ssh remote), so it stays as written.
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
	address := rest[at+1:]
	web := webScheme.MatchString(scheme)
	if web {
		address, _, _ = strings.Cut(address, "#")
	}
	user := ""
	if at > 0 && !web {
		user, _, _ = strings.Cut(authority[:at], ":")
	}
	if user != "" {
		user += "@"
	}
	return scheme + "://" + user + withoutSecretParams(address)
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
	query = secretParam.ReplaceAllString("?"+query, "")
	if query != "" {
		query = "?" + query[1:]
	}
	return before + query + fragment
}
