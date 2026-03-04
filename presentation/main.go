// POC: One-shot entrypoint — single task from args. For interactive CLI use presentation/cli.
package main

import (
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

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s \"<task>\"\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  For interactive session use: codara (see presentation/cli)\n")
		fmt.Fprintf(os.Stderr, "  CODARA_LLM=claudecode|claude-code|anthropic|gemini|ollama|mock (default: claude-code).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_PATH_ROOT=dir — restrict path params to this root. CODARA_MAX_TOOL_CALLS=N (default 200).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_CONTEXT_WINDOW=N — max messages in context window (default 40, 0=unlimited).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_LSP=1 — enable LSP tools (goto_definition, find_references, get_hover, get_diagnostics, rename_symbol).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_MCP=1 — enable MCP tools (mcp_connect, mcp_list_tools, mcp_call_tool).\n")
		fmt.Fprintf(os.Stderr, "  CODARA_MCP_CONFIG=path — JSON config to auto-connect MCP servers at startup.\n")
		fmt.Fprintf(os.Stderr, "  CODARA_AUDIT_LOG=1|stderr|path — structured JSON audit log (stderr or file).\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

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

func llmEnv() string {
	s := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if s == "" {
		return "claude-code"
	}
	return s
}
