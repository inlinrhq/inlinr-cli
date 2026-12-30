package deps

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/inlinrhq/inlinr-cli/internal/gitctx"
)

// When each repository may be checked again, beside the queue in ~/.inlinr.
// The heartbeat path reads it on every flush, so the answer has to come from
// one small file and never from the network: a repository is asked about at
// most once a day, whatever the editor does.

// StatePath is where the schedule is stored.
func StatePath(home string) string {
	return filepath.Join(home, "deps-sync.json")
}

type state map[string]int64 // remote → unix seconds of the next check

func load(home string) state {
	data, err := os.ReadFile(StatePath(home))
	if err != nil {
		return state{}
	}
	var s state
	if json.Unmarshal(data, &s) != nil || s == nil {
		return state{}
	}
	return s
}

// Due reports whether `remote` may be checked now.
func Due(home, remote string, now time.Time) bool {
	return now.Unix() >= load(home)[remote]
}

// NextDue returns the first repository of `dirs` (remote → a folder inside
// it) that may be checked now, as its root and its remote, or "" twice.
//
// The repository found on disk must be the one the beat names: a wrong folder
// would send one project's dependencies under another's name.
func NextDue(home string, dirs map[string]string, now time.Time) (root, remote string) {
	schedule := load(home)
	for _, r := range slices.Sorted(maps.Keys(dirs)) {
		if now.Unix() < schedule[r] {
			continue
		}
		found := gitctx.Root(dirs[r])
		if found != "" && sameRemote(gitctx.Resolve(found).Remote, r) {
			return found, r
		}
	}
	return "", ""
}

// sameRemote: the same address, give or take case and a trailing `.git` or
// slash.
func sameRemote(a, b string) bool {
	trim := func(s string) string {
		return strings.TrimSuffix(strings.TrimRight(s, "/"), ".git")
	}
	return a != "" && strings.EqualFold(trim(a), trim(b))
}

// Defer records that `remote` is not to be checked before `until`. Entries
// long past are dropped so the file does not grow with every clone ever
// opened.
func Defer(home, remote string, until time.Time) error {
	s := load(home)
	cutoff := time.Now().Add(-30 * 24 * time.Hour).Unix()
	for k, v := range s {
		if v < cutoff {
			delete(s, k)
		}
	}
	s[remote] = until.Unix()
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	path := StatePath(home)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
