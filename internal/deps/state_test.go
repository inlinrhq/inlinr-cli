package deps

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// clone writes the .git a repository with this remote has, and returns a
// folder inside it.
func clone(t *testing.T, remote string) (root, inside string) {
	t.Helper()
	root = t.TempDir()
	inside = filepath.Join(root, "src", "lib")
	for _, dir := range []string{filepath.Join(root, ".git"), inside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := "[remote \"origin\"]\n\turl = " + remote + "\n"
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, inside
}

func TestNextDueTakesEachRepositoryInTurn(t *testing.T) {
	home, now := t.TempDir(), time.Now()
	const a, b = "git@host.dev:acme/a.git", "https://host.dev/acme/b.git"
	rootA, inA := clone(t, a)
	rootB, inB := clone(t, "https://me:invented@host.dev/acme/b.git")
	dirs := map[string]string{a: inA, b: inB}

	for _, want := range []struct{ root, remote string }{{rootA, a}, {rootB, b}, {"", ""}} {
		root, remote := NextDue(home, dirs, now)
		if root != want.root || remote != want.remote {
			t.Fatalf("got %q %q, want %+v", root, remote, want)
		}
		if remote != "" {
			if err := Defer(home, remote, now.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if root, _ := NextDue(home, dirs, now.Add(2*time.Hour)); root != rootA {
		t.Errorf("due again: got %q, want %q", root, rootA)
	}
}

func TestNextDueRefusesAnotherRepository(t *testing.T) {
	const a = "git@host.dev:acme/a.git"
	_, inB := clone(t, "git@host.dev:acme/b.git")
	for name, dir := range map[string]string{
		"another repository": inB,
		"no repository":      t.TempDir(),
		"a deleted folder":   filepath.Join(t.TempDir(), "gone"),
	} {
		if root, _ := NextDue(t.TempDir(), map[string]string{a: dir}, time.Now()); root != "" {
			t.Errorf("%s: got %q, want nothing", name, root)
		}
	}
}

func TestSameRemote(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"https://host.dev/Acme/a.git", "https://host.dev/acme/a/", true},
		{"git@host.dev:acme/a.git", "git@host.dev:acme/ab.git", false},
		{"", "", false},
	} {
		if got := sameRemote(c.a, c.b); got != c.want {
			t.Errorf("sameRemote(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
