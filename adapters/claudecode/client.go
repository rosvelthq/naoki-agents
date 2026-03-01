package claudecode

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"codara/core/lib/chat"
	"codara/core/ports"
)

const (
	envCLIPath    = "CLAUDE_CODE_CLI_PATH"
	envTimeoutSec = "CLAUDE_CODE_CLI_TIMEOUT_SEC"
	defaultCLI    = "claude"
	defaultTimeoutSec = 60
)

// Ensure Client implements the CompletionPort.
var _ ports.CompletionPort = (*Client)(nil)

// Client invokes the Claude Code CLI (the product) in headless mode and returns the assistant response.
// Auth is handled by Claude Code; user must run "claude auth login" or configure Claude Code separately.
type Client struct {
	cliPath   string
	timeout   time.Duration
	workingDir string
}

// New returns a client that runs the Claude Code CLI. Uses CLAUDE_CODE_CLI_PATH (default "claude")
// and CLAUDE_CODE_CLI_TIMEOUT_SEC (default 60).
func New() *Client {
	path := os.Getenv(envCLIPath)
	if path == "" {
		path = defaultCLI
	}
	sec := defaultTimeoutSec
	if s := os.Getenv(envTimeoutSec); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			sec = n
		}
	}
	return &Client{
		cliPath:   path,
		timeout:   time.Duration(sec) * time.Second,
		workingDir: os.Getenv("CLAUDE_CODE_CLI_WORKING_DIR"),
	}
}

// Complete builds a single prompt from the context, runs the Claude Code CLI with -p, and returns
// the stdout so the main loop can ParseCall the response (implements ports.CompletionPort).
func (c *Client) Complete(ctx *chat.ContextManager) (string, error) {
	prompt := c.buildPrompt(ctx)
	cmdCtx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, c.cliPath, "-p", prompt)
	cmd.Stdin = nil
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if c.workingDir != "" {
		cmd.Dir = c.workingDir
	}

	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	errStr := strings.TrimSpace(stderr.String())

	if cmdCtx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("claude code CLI timed out after %v: %s", c.timeout, errStr)
	}
	if err != nil {
		if errStr != "" {
			return "", fmt.Errorf("claude code CLI failed: %w — stderr: %s", err, errStr)
		}
		return "", fmt.Errorf("claude code CLI failed: %w (run 'claude auth login' if auth is required)", err)
	}

	if out == "" {
		return "", fmt.Errorf("claude code CLI produced no output")
	}
	return out, nil
}

// buildPrompt formats the full conversation (system + messages) into one text block for a single -p argument.
func (c *Client) buildPrompt(ctx *chat.ContextManager) string {
	var b strings.Builder
	b.WriteString(ctx.System())
	b.WriteString("\n\n---\n\nConversation (reply with exactly one JSON object: {\"tool\": \"<name>\", \"params\": {...}} or {\"tool\": \"done\", \"params\": {\"summary\": \"...\"}}):\n\n")
	for _, m := range ctx.Messages() {
		switch m.Role {
		case "user":
			b.WriteString("User: ")
		case "assistant":
			b.WriteString("Assistant: ")
		default:
			b.WriteString(m.Role)
			b.WriteString(": ")
		}
		b.WriteString(m.Content)
		b.WriteString("\n\n")
	}
	b.WriteString("Assistant: ")
	return b.String()
}
