// POC: Autonomous coding agent — agent loop wired with core (lib + ports), LLM adapter (Anthropic or Gemini), system tools.
package main

import (
	"fmt"
	"os"
	"strings"

	"codara/adapters/anthropic"
	"codara/adapters/gemini"
	"codara/adapters/mock"
	"codara/adapters/system"
	"codara/core/lib/chat"
	"codara/core/lib/tools"
	"codara/core/ports"
)

// ANSI styling (no-op if not a TTY; set CODARA_NO_COLOR=1 to disable)
const (
	ansiReset   = "\033[0m"
	ansiDim     = "\033[2m"
	ansiBold    = "\033[1m"
	ansiCyan    = "\033[36m"
	ansiGreen   = "\033[32m"
	ansiYellow  = "\033[33m"
	ansiMagenta = "\033[35m"
)

func style(label, color string) string {
	if os.Getenv("CODARA_NO_COLOR") != "" {
		return label
	}
	return color + label + ansiReset
}

func indentBlock(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i := range lines {
		lines[i] = "  │ " + lines[i]
	}
	return strings.Join(lines, "\n")
}

const systemPromptPrefix = `You are an autonomous coding agent. You have access to the following tools.

Rules:
- Respond ONLY with a single JSON object for the next action. No explanation before or after.
- One action per message. Repeat step-by-step until the task is done.
- Use the "tool" and "params" format shown below.
- When finished, respond with {"tool": "done", "params": {"summary": "<what you accomplished>"}}
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s \"<task>\"\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  Set CODARA_LLM=anthropic (default), gemini, or mock. Mock replays MOCK_SCENARIO JSON file.\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

	// Wire adapters to ports: composite tool provider (extensible — add more adapters via AddProvider)
	toolsProvider := tools.NewRegistryBuilder().
		AddProvider(system.NewRegistry()).
		Build()

	var llm ports.CompletionPort
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM"))) {
	case "gemini":
		llm = gemini.New()
	case "mock":
		llm = mock.New()
	default:
		llm = anthropic.New()
	}

	systemPrompt := systemPromptPrefix + "\n" + toolsProvider.SystemPrompt()
	ctx := chat.NewContextManager(systemPrompt, task)

	// Header
	fmt.Println()
	fmt.Println(style("┌────────────────────────────────────────", ansiDim))
	fmt.Printf("  %s %s\n", style("Task", ansiBold), task)
	fmt.Printf("  %s %s\n", style("LLM", ansiBold), llmEnv())
	fmt.Println(style("└────────────────────────────────────────", ansiDim))
	fmt.Println()

	for {
		response, err := llm.Complete(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "llm error: %v\n", err)
			os.Exit(1)
		}

		ctx.AddAssistant(response)

		// Assistant turn
		fmt.Println(style("▸ ASSISTANT", ansiCyan))
		fmt.Println(indentBlock(response))
		fmt.Println()

		call, err := tools.ParseCall(response)
		if err != nil {
			ctx.AddUser(fmt.Sprintf("Failed to parse your response as JSON: %v. Reply with a valid JSON object with \"tool\" and \"params\" only.", err))
			continue
		}

		if call.Tool == "done" {
			fmt.Println(style("✓ Agent finished.", ansiGreen))
			fmt.Println()
			break
		}

		result := toolsProvider.Execute(*call)

		// Tool result
		fmt.Println(style("◉ TOOL RESULT", ansiGreen), style("("+result.Tool+")", ansiDim))
		fmt.Println(indentBlock(result.Output))
		fmt.Println()

		ctx.AddUser(fmt.Sprintf("Tool result (%s): %s", result.Tool, result.Output))
	}
}

func llmEnv() string {
	s := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if s == "" {
		return "anthropic"
	}
	return s
}
