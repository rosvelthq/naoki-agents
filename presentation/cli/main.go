// CLI entrypoint: interactive session by default, one-shot with -p "<task>".
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	anthropicAgent "codara/adapters/anthropic/agent"
	claudecodeAgent "codara/adapters/claudecode/agent"
	geminiAgent "codara/adapters/gemini/agent"
	"codara/adapters/lsp"
	"codara/adapters/mcp"
	mockAgent "codara/adapters/mock/agent"
	ollamaAgent "codara/adapters/ollama/agent"
	"codara/adapters/system"
	"codara/core/lib/audit"
	"codara/core/lib/chat"
	"codara/core/lib/tools"
	"codara/core/ports"
	"codara/presentation/runner"
)

const (
	promptStr = "> "
	exitMsg   = "Type exit or quit to end the session."
)

func main() {
	oneShot := flag.String("p", "", "Run a single task and exit (one-shot). Omit for interactive session.")
	flag.Parse()

	builder := tools.NewRegistryBuilder().AddProvider(system.NewRegistry(os.Stdin, os.Stderr))
	if os.Getenv("CODARA_LSP") != "" {
		builder = builder.AddProvider(lsp.NewProvider(lsp.NewClient(lsp.DefaultConfig())))
	}
	if os.Getenv("CODARA_MCP") != "" {
		mcpClient := mcp.NewClient()
		if cfgPath := os.Getenv("CODARA_MCP_CONFIG"); cfgPath != "" {
			if cfg, err := mcp.LoadConfig(cfgPath); err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to load MCP config %s: %v\n", cfgPath, err)
			} else {
				if _, err := cfg.ConnectAll(mcpClient); err != nil {
					fmt.Fprintf(os.Stderr, "warning: MCP auto-connect: %v\n", err)
				}
			}
		}
		builder = builder.AddProvider(mcp.NewProvider(mcpClient))
	}
	toolsProvider := builder.Build()
	specs := toolsProvider.Specs()
	actionValidator := tools.NewValidator(toolsProvider, tools.ValidatorOpts{
		PathRoot: os.Getenv("CODARA_PATH_ROOT"),
	})
	auditLog := audit.FromEnv()
	maxToolCalls := 200
	if n := os.Getenv("CODARA_MAX_TOOL_CALLS"); n != "" {
		if v, err := strconv.Atoi(n); err == nil && v > 0 {
			maxToolCalls = v
		}
	}
	contextWindow := 40
	if n := os.Getenv("CODARA_CONTEXT_WINDOW"); n != "" {
		if v, err := strconv.Atoi(n); err == nil && v > 0 {
			contextWindow = v
		}
	}

	nativeToolUse := false
	var agent ports.Agent
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM"))) {
	case "claudecode":
		agent = claudecodeAgent.New()
	case "anthropic":
		agent = anthropicAgent.New(specs)
		nativeToolUse = true
	case "gemini":
		agent = geminiAgent.New(specs)
		nativeToolUse = true
	case "ollama":
		agent = ollamaAgent.New()
	case "mock":
		agent = mockAgent.New()
	case "claude-code":
		agent = anthropicAgent.NewCode(specs)
		nativeToolUse = true
	default:
		agent = anthropicAgent.NewCode(specs)
		nativeToolUse = true
	}

	var systemPrompt string
	if nativeToolUse {
		systemPrompt = runner.NativeToolUseSystemPrompt
	} else {
		systemPrompt = runner.FallbackSystemPromptPrefix + "\n" + toolsProvider.SystemPrompt()
	}

	if *oneShot != "" {
		runOneShot(systemPrompt, *oneShot, nativeToolUse, agent, toolsProvider, actionValidator, auditLog, maxToolCalls, contextWindow)
		return
	}

	runInteractive(systemPrompt, agent, toolsProvider, actionValidator, auditLog, maxToolCalls, contextWindow)
}

func runOneShot(systemPrompt, task string, nativeToolUse bool, agent ports.Agent, toolsProvider tools.Provider, actionValidator *tools.ActionValidator, auditLog *audit.Logger, maxToolCalls, contextWindow int) {
	ctx := chat.NewContextManager(systemPrompt, task).WithMaxMessages(contextWindow)
	fmt.Println()
	fmt.Println(runner.Style("┌────────────────────────────────────────", runner.AnsiDim))
	fmt.Printf("  %s %s\n", runner.Style("Task", runner.AnsiBold), task)
	fmt.Printf("  %s %s\n", runner.Style("LLM", runner.AnsiBold), llmEnv())
	if nativeToolUse {
		fmt.Printf("  %s native tool-use API\n", runner.Style("Mode", runner.AnsiBold))
	} else {
		fmt.Printf("  %s text fallback (ParseCall)\n", runner.Style("Mode", runner.AnsiBold))
	}
	fmt.Println(runner.Style("└────────────────────────────────────────", runner.AnsiDim))
	fmt.Println()
	_, err := runner.RunTask(ctx, agent, toolsProvider, actionValidator, auditLog, maxToolCalls, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "agent error: %v\n", err)
		os.Exit(1)
	}
}

func runInteractive(systemPrompt string, agent ports.Agent, toolsProvider tools.Provider, actionValidator *tools.ActionValidator, auditLog *audit.Logger, maxToolCalls, contextWindow int) {
	fmt.Println()
	fmt.Println(runner.Style("┌── Codara interactive session ──", runner.AnsiDim))
	fmt.Printf("  %s %s\n", runner.Style("LLM", runner.AnsiBold), llmEnv())
	fmt.Printf("  %s\n", runner.Style(exitMsg, runner.AnsiDim))
	fmt.Println(runner.Style("└────────────────────────────────────────", runner.AnsiDim))
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	var ctx *chat.ContextManager

	for {
		fmt.Print(promptStr)
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		switch strings.ToLower(line) {
		case "exit", "quit":
			return
		}

		if ctx == nil {
			ctx = chat.NewContextManager(systemPrompt, line).WithMaxMessages(contextWindow)
		} else {
			ctx.AddUser(line)
		}

		_, err := runner.RunTask(ctx, agent, toolsProvider, actionValidator, auditLog, maxToolCalls, os.Stdout)
		if err != nil {
			fmt.Fprintf(os.Stderr, "agent error: %v\n", err)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "read error: %v\n", err)
		os.Exit(1)
	}
}

func llmEnv() string {
	s := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if s == "" {
		return "claude-code"
	}
	return s
}
