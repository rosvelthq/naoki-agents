package agent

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
	envCLIPath         = "CLAUDE_CODE_CLI_PATH"
	envTimeoutSec      = "CLAUDE_CODE_CLI_TIMEOUT_SEC"
	envSkipPerms       = "CLAUDE_CODE_CLI_SKIP_PERMISSIONS"
	envExtraArgs       = "CLAUDE_CODE_CLI_ARGS"
	envDisableTools    = "CLAUDE_CODE_CLI_DISABLE_TOOLS"
	envDisableMCP      = "CLAUDE_CODE_CLI_DISABLE_MCP"
	defaultCLI         = "claude"
	defaultTimeoutSec  = 60 * 10
)

var _ ports.Agent = (*Client)(nil)

// Client invokes the Claude Code CLI (the product) in headless mode and returns the assistant response.
// Auth is handled by Claude Code; user must run "claude auth login" or configure Claude Code separately.
type Client struct {
	cliPath       string
	timeout       time.Duration
	workingDir    string
	skipPerms     bool
	extraArgs     []string
	disableTools  bool
	disableMCP    bool // when true, pass --strict-mcp-config so Claude Code ignores its MCP config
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
	disableTools := parseBoolWithDefault(os.Getenv(envDisableTools), true)
	// When disabling tools, also disable Claude Code's MCP by default so it only sees app tools from the prompt.
	disableMCP := parseBoolWithDefault(os.Getenv(envDisableMCP), disableTools)
	return &Client{
		cliPath:      path,
		timeout:      time.Duration(sec) * time.Second,
		workingDir:   os.Getenv("CLAUDE_CODE_CLI_WORKING_DIR"),
		skipPerms:    parseBoolWithDefault(os.Getenv(envSkipPerms), false),
		extraArgs:    splitArgs(os.Getenv(envExtraArgs)),
		disableTools: disableTools,
		disableMCP:   disableMCP,
	}
}

// Complete builds a single prompt from the context, runs the Claude Code CLI with -p, and returns
// a text-only Response so the main loop can ParseCall as fallback.
func (c *Client) Complete(ctx *chat.ContextManager) (*chat.Response, error) {
	prompt := c.buildPrompt(ctx)
	cmdCtx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	// Write prompt to prompt.text at project root for inspection
	// _ = os.WriteFile(os.Getenv("CODARA_ROOT") + "/prompt.md", []byte(prompt), 0644)

	args := make([]string, 0, 4+len(c.extraArgs))
	if c.skipPerms {
		args = append(args, "--dangerously-skip-permissions")
	}
	if c.disableTools {
		// Run Claude in decision-only mode. Tool execution is handled by Codara.
		args = append(args, "--tools", "")
	}
	if c.disableMCP {
		// Ignore Claude Code's MCP config so it only sees tools from our system prompt (app tools).
		args = append(args, "--strict-mcp-config")
	}
	args = append(args, c.extraArgs...)
	args = append(args, "-p", prompt)
	cmd := exec.CommandContext(cmdCtx, c.cliPath, args...)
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
		return nil, fmt.Errorf("claude code CLI timed out after %v: %s", c.timeout, errStr)
	}
	if err != nil {
		if errStr != "" {
			return nil, fmt.Errorf("claude code CLI failed: %w — stderr: %s", err, errStr)
		}
		return nil, fmt.Errorf("claude code CLI failed: %w (run 'claude auth login' if auth is required)", err)
	}

	if out == "" {
		return nil, fmt.Errorf("claude code CLI produced no output")
	}
	return chat.TextResponse(out), nil
}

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
		b.WriteString(m.TextContent())
		b.WriteString("\n\n")
	}
	b.WriteString("Assistant: ")
	return b.String()
}

func parseBoolWithDefault(value string, defaultValue bool) bool {
	if value == "" {
		return defaultValue
	}
	v, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return defaultValue
	}
	return v
}

func splitArgs(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return strings.Fields(raw)
}
