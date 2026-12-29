package gitctx

import (
	"strings"
	"testing"
)

const fakeToken = "faketoken1"

// The server applies the same table (`src/lib/deps/range-secrets.test.ts` in
// inlinr-web).
func TestWithoutRangeSecrets(t *testing.T) {
	for in, want := range map[string]string{
		"git+https://" + fakeToken + "@git.acme.dev/a/b.git":                                                           "git+https://git.acme.dev/a/b.git",
		"https://me:" + fakeToken + "@gitlab/a/b.git#v1.2.0":                                                           "https://gitlab/a/b.git#v1.2.0",
		"git+https://" + fakeToken + "@github.com/a/b.git#semver:^1.0.0":                                               "git+https://github.com/a/b.git#semver:^1.0.0",
		"https://" + fakeToken + "@github.com/a/b#@acme/ui@1.2.3":                                                      "https://github.com/a/b#@acme/ui@1.2.3",
		"https://me:p#" + fakeToken + "@git.acme.dev/a/b":                                                              "https://git.acme.dev/a/b",
		"https://npm.acme.dev/b.tgz?token=" + fakeToken:                                                                "https://npm.acme.dev/b.tgz",
		"https://npm.acme.dev/b.tgz#access_token=" + fakeToken:                                                         "https://npm.acme.dev/b.tgz",
		"git+ssh://git:" + fakeToken + "@git.acme.dev/a/b.git#v1":                                                      "git+ssh://git@git.acme.dev/a/b.git#v1",
		"github:me:" + fakeToken + "@acme/lib#v2":                                                                      "github:acme/lib#v2",
		"gitlab:" + fakeToken + "@acme/lib":                                                                            "gitlab:acme/lib",
		"me:" + fakeToken + "@git.acme.dev/a/b":                                                                        "git.acme.dev/a/b",
		"patch:lib@https%3A%2F%2F" + fakeToken + "%40git.acme.dev%2Fa%2Fb.git#./lib.patch":                             "patch:lib@https://git.acme.dev/a/b.git#./lib.patch",
		"https://proxy.dev/https://me:" + fakeToken + "@github.com/a/b.git":                                            "https://proxy.dev/https://github.com/a/b.git",
		"git://" + fakeToken + ":x-oauth-basic@github.com/a/b.git#v1":                                                  "git://github.com/a/b.git#v1",
		"git+ssh://" + fakeToken + ":x-oauth-basic@github.com/a/b.git":                                                 "git+ssh://github.com/a/b.git",
		"//me:" + fakeToken + "@git.acme.dev/a/b":                                                                      "//git.acme.dev/a/b",
		"https://me:p/" + fakeToken + "@git.acme.dev/a/b#@acme/ui@1.2.3":                                               "https://git.acme.dev/a/b#@acme/ui@1.2.3",
		"git+https://me:" + fakeToken + "@git.acme.dev/a/b.git#feat/x@y/z":                                             "git+https://git.acme.dev/a/b.git#feat/x@y/z",
		"https://npm.acme.dev/b.tgz?token=" + fakeToken + "&v=2#v1":                                                    "https://npm.acme.dev/b.tgz?v=2#v1",
		"https://npm.acme.dev/ghp_" + strings.Repeat("a1", 18) + "/b.tgz":                                              "https://npm.acme.dev/<token>/b.tgz",
		"patch:lib@https%3A%2F%2F" + fakeToken + "%40git.acme.dev%2Fa%2Fb.git#./100%.patch":                            "patch:lib@https://git.acme.dev/a/b.git#./100%.patch",
		"patch:lib@patch%3Alib@https%253A%252F%252F" + fakeToken + "%2540git.acme.dev%252Fa.git%23~/a.patch#~/b.patch": "patch:lib@patch:lib@https://git.acme.dev/a.git#~/a.patch#~/b.patch",
		"key" + strings.Repeat("a@", 1000) + "":                                                                        "",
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
		"git+ssh://git@github.com/acme/mono.git#workspace=@acme/ui",
		"https://github.com/acme/mono.git#workspace=@acme/ui&tag=@acme/ui/2.1.0",
		"https://github.com/acme/mono.git#acme-ui@1.2.0/build",
		"git+ssh://github.com:acme/lib.git#ui@1.2.3",
		"git+ssh://me@git.acme.dev:2222/a/b.git",
		"http://localhost:4873/@acme/ui/-/ui-1.0.0.tgz",
		"packages/*",
		"!apps/legacy/**",
	} {
		if got := WithoutRangeSecrets(rng); got != rng {
			t.Errorf("%s became %s", rng, got)
		}
	}
}
