package output

import (
	"context"
	"encoding/json"
	"errors"
)

// ErrGuestToolUnsupported means the adapter or guest has no /tools surface.
// Callers should fall back to Exec-based implementations.
var ErrGuestToolUnsupported = errors.New("guest tool unsupported")

// GuestToolResult is the JSON body from nkpod POST /tools/{tool}.
type GuestToolResult struct {
	OK      bool   `json:"ok"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

// GuestToolRunner is implemented by environment adapters that can invoke
// allowlisted in-guest tools (nkpod POST /tools/{name}). Shell/exec is not
// exposed here — use Environment.Exec.
type GuestToolRunner interface {
	RunTool(ctx context.Context, name string, args json.RawMessage) (GuestToolResult, error)
}
