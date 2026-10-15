package core

import (
	"context"
	"fmt"
	"time"
)

// SetupWaiter is offered by hosts whose workspaces boot in phases: the repository
// is cloned, then dependencies install, then the app starts. Codex cloud and
// Cursor cloud agents run that install step before the agent gets the workspace;
// here the agent is already talking while it runs, so commands wait for it
// instead of racing it ("vite: not found" mid npm ci, then retries).
type SetupWaiter interface {
	// WaitForSetup blocks while the workspace is still being set up, for a
	// bounded time, and reports how long it waited and whether setup was still
	// running when it gave up.
	WaitForSetup(ctx context.Context) (waited time.Duration, stillRunning bool)
}

// WaitForSetup waits on host when it can and returns a line for the command's
// output, or "" when there was nothing to wait for.
func WaitForSetup(ctx context.Context, host Host) string {
	w, ok := host.(SetupWaiter)
	if !ok {
		return ""
	}
	waited, still := w.WaitForSetup(ctx)
	switch {
	case still:
		return fmt.Sprintf("note: the environment is still installing dependencies (waited %ds); commands may fail until it finishes — do not run the install yourself", int(waited.Seconds()))
	case waited >= time.Second:
		return fmt.Sprintf("note: waited %ds for the environment to finish installing dependencies", int(waited.Seconds()))
	}
	return ""
}

// WithSetupNote appends note to a tool's output on its own line.
func WithSetupNote(content, note string) string {
	if note == "" {
		return content
	}
	return content + "\n" + note
}
