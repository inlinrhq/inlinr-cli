package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRepoDirs(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	env := `{"git@x:a.git":` + quote(a) + `,"https://me:invented@x.dev/b.git":` + quote(b) + `,"git@x:rel.git":"src"}`
	both := map[string]string{"git@x:a.git": a, "https://x.dev/b.git": b}
	for name, c := range map[string]struct {
		env, entity, remote string
		want                map[string]string
	}{
		"the extension's batch":       {env, "src/a.ts", "git@x:a.git", both},
		"an extension that says none": {"", "src/a.ts", "git@x:a.git", map[string]string{}},
		"an absolute path":            {"", filepath.Join(a, "a.ts"), "git@x:a.git", map[string]string{"git@x:a.git": a}},
		"no remote":                   {"", filepath.Join(a, "a.ts"), "", map[string]string{}},
		"not JSON":                    {"{", "src/a.ts", "git@x:a.git", map[string]string{}},
	} {
		if got := repoDirs(c.env, c.entity, c.remote); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func quote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}
