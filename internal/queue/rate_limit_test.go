package queue

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/inlinrhq/inlinr-cli/internal/heartbeat"
)

func strp(s string) *string { return &s }

func TestShouldEmitSuppressesWithinWindow(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	h := heartbeat.Heartbeat{
		Entity: "a.ts", Branch: strp("main"), Editor: strp("vscode"), Time: 1000.0,
	}
	ok, err := q.ShouldEmit(ctx, h, 120)
	if err != nil || !ok {
		t.Fatalf("first beat should emit, got ok=%v err=%v", ok, err)
	}
	if err := q.MarkEmitted(ctx, h); err != nil {
		t.Fatal(err)
	}

	h.Time = 1030.0 // 30s later, within 120s window
	ok, _ = q.ShouldEmit(ctx, h, 120)
	if ok {
		t.Error("beat 30s later should be suppressed")
	}
}

func TestShouldEmitAllowsWriteWithinWindow(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	h := heartbeat.Heartbeat{Entity: "a.ts", Editor: strp("vscode"), Time: 1000.0}
	_ = q.MarkEmitted(ctx, h)

	h.Time = 1005.0
	h.IsWrite = true
	ok, _ := q.ShouldEmit(ctx, h, 120)
	if !ok {
		t.Error("is_write beat should always emit regardless of rate-limit")
	}
}

func TestShouldEmitAllowsAfterWindow(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	h := heartbeat.Heartbeat{Entity: "a.ts", Editor: strp("vscode"), Time: 1000.0}
	_ = q.MarkEmitted(ctx, h)

	h.Time = 1200.0 // 200s later, outside 120s window
	ok, _ := q.ShouldEmit(ctx, h, 120)
	if !ok {
		t.Error("beat outside rate-limit window should emit")
	}
}

func TestShouldEmitDifferentEntitiesIndependent(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	_ = q.MarkEmitted(ctx, heartbeat.Heartbeat{Entity: "a.ts", Editor: strp("vscode"), Time: 1000.0})

	ok, _ := q.ShouldEmit(ctx, heartbeat.Heartbeat{
		Entity: "b.ts", Editor: strp("vscode"), Time: 1010.0,
	}, 120)
	if !ok {
		t.Error("different entity should emit independently")
	}
}

func TestShouldEmitZeroRateLimitDisables(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	h := heartbeat.Heartbeat{Entity: "a.ts", Editor: strp("vscode"), Time: 1000.0}
	_ = q.MarkEmitted(ctx, h)

	h.Time = 1001.0
	ok, _ := q.ShouldEmit(ctx, h, 0)
	if !ok {
		t.Error("rate-limit 0 should disable throttling")
	}
}

func TestShouldEmitLetsACategoryChangeThrough(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	send := func(entity, category string, at float64) bool {
		h := heartbeat.Heartbeat{Entity: entity, Category: strp(category), Time: at}
		ok, err := q.ShouldEmit(ctx, h, 120)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			if err := q.MarkEmitted(ctx, h); err != nil {
				t.Fatal(err)
			}
		}
		return ok
	}
	for _, step := range []struct {
		entity, category string
		at               float64
		want             bool
	}{
		{"a.ts", "coding", 1000, true},
		{"b.ts", "coding", 1001, true},
		{"b.ts", "building", 1002, true},
		{"b.ts", "building", 1003, false},
		// Back to coding, in the file the build did not run from.
		{"a.ts", "coding", 1005, true},
		{"a.ts", "coding", 1006, false},
		{"b.ts", "coding", 1007, false},
	} {
		if got := send(step.entity, step.category, step.at); got != step.want {
			t.Errorf("%+v: got %v", step, got)
		}
	}
}

func TestShouldEmitKeepsProjectsWithNoFileApart(t *testing.T) {
	q, _ := Open(filepath.Join(t.TempDir(), "q.db"))
	defer q.Close()
	ctx := context.Background()

	a := heartbeat.Heartbeat{Entity: "vscode", Type: "app", ProjectGitRemote: "r1", Time: 1000}
	if err := q.MarkEmitted(ctx, a); err != nil {
		t.Fatal(err)
	}
	b := a
	b.ProjectGitRemote, b.Time = "r2", 1010
	if ok, err := q.ShouldEmit(ctx, b, 120); err != nil || !ok {
		t.Errorf("another project should be sent: %v %v", ok, err)
	}
	a.Time = 1010
	if ok, _ := q.ShouldEmit(ctx, a, 120); ok {
		t.Error("the same project should be throttled")
	}
}
