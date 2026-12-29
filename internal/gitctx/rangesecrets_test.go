package gitctx

import "testing"

const fakeToken = "faketoken1"

// The server applies the same table (`src/lib/deps/range-secrets.test.ts` in
// inlinr-web).
func TestWithoutRangeSecrets(t *testing.T) {
	for in, want := range map[string]string{
		"git+https://" + fakeToken + "@git.acme.dev/a/b.git":                               "git+https://git.acme.dev/a/b.git",
		"https://me:" + fakeToken + "@gitlab/a/b.git#v1.2.0":                               "https://gitlab/a/b.git#v1.2.0",
		"git+https://" + fakeToken + "@github.com/a/b.git#semver:^1.0.0":                   "git+https://github.com/a/b.git#semver:^1.0.0",
		"https://" + fakeToken + "@github.com/a/b#@acme/ui@1.2.3":                          "https://github.com/a/b#@acme/ui@1.2.3",
		"https://me:p#" + fakeToken + "@git.acme.dev/a/b":                                  "https://git.acme.dev/a/b",
		"https://npm.acme.dev/b.tgz?token=" + fakeToken:                                    "https://npm.acme.dev/b.tgz",
		"https://npm.acme.dev/b.tgz#access_token=" + fakeToken:                             "https://npm.acme.dev/b.tgz",
		"git+ssh://git:" + fakeToken + "@git.acme.dev/a/b.git#v1":                          "git+ssh://git@git.acme.dev/a/b.git#v1",
		"github:me:" + fakeToken + "@acme/lib#v2":                                          "github:acme/lib#v2",
		"gitlab:" + fakeToken + "@acme/lib":                                                "gitlab:acme/lib",
		"me:" + fakeToken + "@git.acme.dev/a/b":                                            "git.acme.dev/a/b",
		"patch:lib@https%3A%2F%2F" + fakeToken + "%40git.acme.dev%2Fa%2Fb.git#./lib.patch": "patch:lib@https://git.acme.dev/a/b.git#./lib.patch",
	} {
		if got := WithoutRangeSecrets(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
		if got := WithoutRangeSecrets(want); got != want {
			t.Errorf("%s changed again: %s", want, got)
		}
	}
	for _, rng := range []string{
		"^19.0.0",
		">=1.2.0 <2 || ^3",
		"latest",
		"workspace:*",
		"catalog:react17",
		"npm:typescript@5.9.3",
		"npm:@acme/ts@~5.9.3",
		"jsr:@std/path@1.0.0",
		"file:../lib",
		"link:./packages/ui",
		"acme/lib#v2",
		"github:acme/lib#@acme/ui@1.2.3",
		"git@github.com:acme/lib.git#v2",
		"git+ssh://git@github.com/acme/lib.git#main",
		"https://codeload.github.com/acme/lib/tar.gz/abc123",
		"patch:react@npm%3A19.1.0#./.yarn/patches/react.patch",
		"patch:react@npm:19.1.0#~/.yarn/patches/react-npm-19.1.0-ab.patch",
		"packages/*",
		"!apps/legacy/**",
	} {
		if got := WithoutRangeSecrets(rng); got != rng {
			t.Errorf("%s became %s", rng, got)
		}
	}
}
