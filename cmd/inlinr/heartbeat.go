package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/inlinrhq/inlinr-cli/internal/api"
	"github.com/inlinrhq/inlinr-cli/internal/config"
	"github.com/inlinrhq/inlinr-cli/internal/gitctx"
	"github.com/inlinrhq/inlinr-cli/internal/heartbeat"
	"github.com/inlinrhq/inlinr-cli/internal/queue"
	"github.com/inlinrhq/inlinr-cli/internal/report"
)

const batchSize = 25

func runHeartbeat(args []string) error {
	fs := flag.NewFlagSet("heartbeat", flag.ExitOnError)
	entity := fs.String("entity", "", "file path of the active document")
	entityType := fs.String("type", "file", "entity type: file|app|domain")
	timeFlag := fs.Float64("time", float64(time.Now().UnixMilli())/1000.0, "unix timestamp (seconds, fractional ok)")
	projectRemote := fs.String("project-git-remote", "", "git remote URL of the project")
	project := fs.String("project", "", "folder name, for a folder with no git remote (the remote wins when both are given)")
	branch := fs.String("branch", "", "git branch name")
	language := fs.String("language", "", "language identifier")
	category := fs.String("category", "coding", "coding|debugging|building|code-reviewing|writing-tests")
	isWrite := fs.Bool("write", false, "true on save")
	lineno := fs.Int("lineno", -1, "current line number (1-based)")
	cursorpos := fs.Int("cursorpos", -1, "current cursor character offset")
	lines := fs.Int("lines-in-file", -1, "total line count in the file")
	aiTool := fs.String("ai-tool", "", "copilot|cursor|claude-code|codeium|windsurf|aider|codex|gemini-cli|opencode")
	aiChanges := fs.Int("ai-line-changes", -1, "net lines changed by AI in the current window")
	humanChanges := fs.Int("human-line-changes", -1, "net lines changed by human in the current window")
	linesAdded := fs.Int("lines-added", -1, "lines added in the current window (any author)")
	linesDeleted := fs.Int("lines-deleted", -1, "lines deleted in the current window (any author)")
	aiLinesAdded := fs.Int("ai-lines-added", -1, "lines added by AI in the current window")
	aiLinesDeleted := fs.Int("ai-lines-deleted", -1, "lines deleted by AI in the current window")
	aiSession := fs.String("ai-session", "", "assistant conversation id these beats belong to")
	aiModel := fs.String("ai-model", "", "assistant model, e.g. claude-opus-5")
	aiInputTokens := fs.Int64("ai-input-tokens", -1, "input tokens consumed by the assistant")
	aiOutputTokens := fs.Int64("ai-output-tokens", -1, "output tokens produced by the assistant")
	aiCacheReadTokens := fs.Int64("ai-cache-read-tokens", -1, "cached input tokens re-read by the assistant")
	aiCacheWriteTokens := fs.Int64("ai-cache-write-tokens", -1, "input tokens written to the assistant's prompt cache")
	editor := fs.String("editor", "", "editor id (vscode, intellij, neovim, ...)")
	editorVersion := fs.String("editor-version", "", "host editor version, e.g. 1.99.3 (not the plugin's)")
	plugin := fs.String("plugin", "", "plugin user-agent, e.g. vscode-inlinr/0.1.0")
	extraStdin := fs.Bool("extra-heartbeats", false, "read additional heartbeats as a JSON array from stdin")
	configPath := fs.String("config", "", "path to config.toml (default: ~/.inlinr/config.toml)")
	logFile := fs.String("log-file", "", "append stderr to this file in addition to the console")
	if err := fs.Parse(args); err != nil {
		return err
	}
	closeLog, err := openLogFile(*logFile)
	if err != nil {
		return err
	}
	defer closeLog()

	// Before anything keeps or sends it: the queue, the dependency check.
	*projectRemote = gitctx.WithoutCredentials(*projectRemote)
	folder := projectName(*projectRemote, *project)
	if *projectRemote == "" && folder == "" {
		return errors.New("--project-git-remote or --project is required")
	}
	if *entity == "" {
		return errors.New("--entity is required")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	rep = newReporter(cfg)
	rep.Editor = *editor
	if cfg.Auth.DeviceToken == "" {
		return report.Quiet("not activated — run 'inlinr activate' first")
	}
	// Paused (`inlinr pause`): the beat is dropped, not kept for later, and
	// the queue waits too. Nothing leaves the machine until `inlinr resume`.
	if paused, _ := cfg.PausedAt(time.Now()); paused {
		return nil
	}

	primary := heartbeat.Heartbeat{
		Entity:             *entity,
		Type:               *entityType,
		Time:               *timeFlag,
		ProjectGitRemote:   *projectRemote,
		Project:            folder,
		Branch:             strPtr(*branch),
		Language:           strPtr(*language),
		Category:           strPtr(*category),
		IsWrite:            *isWrite,
		LineNumber:         intPtrOrNil(*lineno),
		CursorPos:          intPtrOrNil(*cursorpos),
		Lines:              intPtrOrNil(*lines),
		AITool:             strPtr(*aiTool),
		AILineChanges:      intPtrOrNil(*aiChanges),
		HumanLineChanges:   intPtrOrNil(*humanChanges),
		LinesAdded:         intPtrOrNil(*linesAdded),
		LinesDeleted:       intPtrOrNil(*linesDeleted),
		AILinesAdded:       intPtrOrNil(*aiLinesAdded),
		AILinesDeleted:     intPtrOrNil(*aiLinesDeleted),
		AISession:          strPtr(*aiSession),
		AIModel:            strPtr(*aiModel),
		AIInputTokens:      int64PtrOrNil(*aiInputTokens),
		AIOutputTokens:     int64PtrOrNil(*aiOutputTokens),
		AICacheReadTokens:  int64PtrOrNil(*aiCacheReadTokens),
		AICacheWriteTokens: int64PtrOrNil(*aiCacheWriteTokens),
		Editor:             strPtr(*editor),
		EditorVersion:      strPtr(*editorVersion),
		Plugin:             strPtr(*plugin),
	}
	warnUnknownAITool(&primary)

	qp, err := config.QueuePath()
	if err != nil {
		return err
	}
	q, err := queue.Open(qp)
	if err != nil {
		return err
	}
	defer q.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Apply per-(entity, branch, editor, category) rate-limit from config. Writes always
	// pass through regardless of the rate-limit (save events are signal-rich).
	rateLimit := cfg.Behavior.HeartbeatRateLimitSeconds
	if err := enqueue(ctx, q, primary, rateLimit, cfg); err != nil {
		return err
	}

	if *extraStdin {
		if err := enqueueFromStdin(ctx, q, rateLimit, cfg); err != nil {
			return fmt.Errorf("stdin beats: %w", err)
		}
	}

	// After the beats are queued, before the network: the check only reads a
	// small file, and spawning it here means a failed flush does not skip it.
	maybeSyncDeps(cfg, repoDirs(os.Getenv(repoDirsEnv), *entity, *projectRemote))

	return flush(ctx, q, cfg)
}

func flush(ctx context.Context, q *queue.Queue, cfg config.Config) error {
	client := api.New(config.APIURL, cfg.Auth.DeviceToken, "inlinr-cli/"+Version)
	for {
		b, err := q.Take(ctx, batchSize)
		if err != nil {
			return fmt.Errorf("take batch: %w", err)
		}
		if len(b.Beats) == 0 {
			return nil
		}
		// Collapse consecutive near-duplicates before sending. The duplicates'
		// rows are still acked (deleted) via b.IDs — we just send fewer beats.
		sendable := dedupBeats(b.Beats)
		_, err = client.SendHeartbeats(ctx, sendable)
		switch {
		case err == nil:
			if err := q.Ack(ctx, b.IDs); err != nil {
				return fmt.Errorf("ack batch: %w", err)
			}
		case errors.Is(err, api.ErrBadRequest):
			// Server says this batch is malformed — drop it so we don't loop.
			_ = q.Ack(ctx, b.IDs)
			return err
		case errors.Is(err, api.ErrAuth):
			// Token dead — stop flushing, surface error to user.
			return report.Quiet("token rejected (401): run 'inlinr activate' to re-auth")
		default:
			// Transient — leave in queue, try again next invocation.
			return fmt.Errorf("send failed, beats requeued: %w", err)
		}
	}
}

// enqueue queues one beat unless the rate limit drops it. The limit goes by
// the real file, so each file still counts once per window; the queue gets
// the beat with what the person chose to hide taken out.
func enqueue(ctx context.Context, q *queue.Queue, h heartbeat.Heartbeat, rateLimit int, cfg config.Config) error {
	ok, err := q.ShouldEmit(ctx, h, rateLimit)
	if err != nil {
		return fmt.Errorf("rate-limit check: %w", err)
	}
	if !ok {
		return nil
	}
	sent := h
	if sent.Type == "" {
		// The flag's default, for a beat of the batch: the same beat then
		// reads the same in the queue whichever way it came.
		sent.Type = "file"
	}
	sent.Hide(cfg.Behavior.HideFileNames, cfg.Behavior.HideBranchNames)
	if err := q.Enqueue(ctx, sent); err != nil {
		return fmt.Errorf("enqueue: %w", err)
	}
	if err := q.MarkEmitted(ctx, h); err != nil {
		return fmt.Errorf("mark emitted: %w", err)
	}
	return nil
}

func enqueueFromStdin(ctx context.Context, q *queue.Queue, rateLimit int, cfg config.Config) error {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	var beats []heartbeat.Heartbeat
	if err := json.Unmarshal(data, &beats); err != nil {
		return fmt.Errorf("parse stdin JSON: %w", err)
	}
	for _, h := range beats {
		warnUnknownAITool(&h)
		h.ProjectGitRemote = gitctx.WithoutCredentials(h.ProjectGitRemote)
		if err := enqueue(ctx, q, h, rateLimit, cfg); err != nil {
			return err
		}
	}
	return nil
}

// warnUnknownAITool sends the beat without an ai_tool the server would
// reject: one bad name must not cost the tracked time. It is a plugin
// passing a name the CLI does not know, so it is reported too.
func warnUnknownAITool(h *heartbeat.Heartbeat) {
	if t := h.DropUnknownAITool(); t != "" {
		fmt.Fprintf(os.Stderr, "inlinr: ignoring unknown ai tool %q\n", t)
		reporter().Message("heartbeat", fmt.Sprintf("ignoring unknown ai tool %q", t))
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intPtrOrNil(i int) *int {
	if i < 0 {
		return nil
	}
	return &i
}

func int64PtrOrNil(i int64) *int64 {
	if i < 0 {
		return nil
	}
	return &i
}

// projectName is the folder name sent for a folder with no git remote: its
// last path segment only, so a path never carries the home folder. Empty
// when there is a remote, which is the project.
func projectName(remote, name string) string {
	if remote != "" {
		return ""
	}
	name = strings.TrimRight(strings.ReplaceAll(name, "\\", "/"), "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return strings.TrimSpace(name)
}
