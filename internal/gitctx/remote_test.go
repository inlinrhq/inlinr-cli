package gitctx

import (
	"path/filepath"
	"testing"
)

func TestWithoutCredentials(t *testing.T) {
	cases := []struct{ remote, want string }{
		{"https://me:s3cret@host.dev/a/b.git", "https://host.dev/a/b.git"},
		{"https://s3cret@github.com/a/b", "https://github.com/a/b"},
		{"HTTP://me:s3cret@host.dev:8080/a/b", "HTTP://host.dev:8080/a/b"},
		{"https://me@corp.fr:s3cret@host.dev/a/b", "https://host.dev/a/b"},
		{"https://me:p@s3cret@host.dev/a/b", "https://host.dev/a/b"},
		{"https://me:ab/s3cret@host.dev/a/b", "https://host.dev/a/b"},
		{"https://me:ab?s3cret@host.dev/a/b", "https://host.dev/a/b"},
		{"https://me:s3cret@host.dev", "https://host.dev"},
		{"https://host.dev/a/b.git?private_token=s3cret", "https://host.dev/a/b.git"},
		{"https://host.dev/git?p=b.git&access_token=s3cret#x", "https://host.dev/git?p=b.git"},
		{"https://me:4b/s3cret@host.dev/a/b", "https://host.dev/a/b"},
		{"https://me:s3cret@host.dev/a/b#x", "https://host.dev/a/b"},
		{"https://host.dev/a/b#access_token=s3cret", "https://host.dev/a/b"},
		{"https://host.dev/git?p=b.git;pat=s3cret", "https://host.dev/git?p=b.git"},
		{"https://host.dev/git?token=s3cret&p=b.git", "https://host.dev/git?p=b.git"},
		{"git+https://me:s3cret@host.dev/a/b", "git+https://host.dev/a/b"},
		{"ssh://git:s3cret@host.dev:2222/a/b", "ssh://git@host.dev:2222/a/b"},
		{"me:s3cret@host.dev/a/b", "host.dev/a/b"},
		// Left as they are.
		{"https://github.com/a/b.git", "https://github.com/a/b.git"},
		{"https://host.dev:8443/@scope/b", "https://host.dev:8443/@scope/b"},
		{"https://github.com:acme/@scope/b.git", "https://github.com:acme/@scope/b.git"},
		{"https://host.dev/git?p=b.git", "https://host.dev/git?p=b.git"},
		{"https://host.dev/git?path=b.git", "https://host.dev/git?path=b.git"},
		{"git.corp.fr:me@corp.fr/b.git", "git.corp.fr:me@corp.fr/b.git"},
		{"http://[::1]:3000/a/b", "http://[::1]:3000/a/b"},
		{"ssh://git@host.dev:2222/a/b.git", "ssh://git@host.dev:2222/a/b.git"},
		{"git@github.com-work:a/b.git", "git@github.com-work:a/b.git"},
		{"host.dev:a/b.git", "host.dev:a/b.git"},
		{"codecommit::eu-west-1://profile@repo", "codecommit::eu-west-1://profile@repo"},
		{"/home/me/code/b", "/home/me/code/b"},
		{`C:\Users\me@corp\b`, `C:\Users\me@corp\b`},
		{"C:/Users/me@corp/b", "C:/Users/me@corp/b"},
		{"", ""},
	}
	for _, c := range cases {
		if got := WithoutCredentials(c.remote); got != c.want {
			t.Errorf("WithoutCredentials(%q) = %q, want %q", c.remote, got, c.want)
		}
	}
}

func TestResolveLeavesTheTokenOut(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, ".git", "config"),
		"[remote \"origin\"]\n\turl = https://me:s3cret@github.com/acme/app.git\n")
	write(t, filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	if got := Resolve(repo).Remote; got != "https://github.com/acme/app.git" {
		t.Errorf("remote = %q", got)
	}
}
