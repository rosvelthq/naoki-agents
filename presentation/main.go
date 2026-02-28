// POC: Autonomous coding agent — agent loop wired with core, LLM adapter (Anthropic or Gemini), system tools.
package main

import (
	"fmt"
	"os"
	"strings"

	"codara/adapters/anthropic"
	"codara/adapters/gemini"
	"codara/adapters/system"
	"codara/core"
)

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
		fmt.Fprintf(os.Stderr, "  Set CODARA_LLM=anthropic (default) or CODARA_LLM=gemini. Gemini uses free model (GEMINI_API_KEY).\n")
		os.Exit(1)
	}
	task := strings.Join(os.Args[1:], " ")

	registry := system.NewRegistry()
	systemPrompt := systemPromptPrefix + "\n" + registry.SystemPrompt()

	ctx := core.NewContextManager(systemPrompt, task)
	llm := strings.ToLower(strings.TrimSpace(os.Getenv("CODARA_LLM")))
	if llm == "" {
		llm = "anthropic"
	}
	fmt.Println("Task:", task)
	fmt.Println("LLM:", llm)
	fmt.Println("---")

	for {
		var response string
		var err error
		switch llm {
		case "gemini":
			response, err = gemini.Call(ctx)
		default:
			response, err = anthropic.Call(ctx)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "llm error: %v\n", err)
			os.Exit(1)
		}

		ctx.AddAssistant(response)
		fmt.Println("[assistant]", response)

		call, err := core.ParseToolCall(response)
		if err != nil {
			ctx.AddUser(fmt.Sprintf("Failed to parse your response as JSON: %v. Reply with a valid JSON object with \"tool\" and \"params\" only.", err))
			continue
		}

		if call.Tool == "done" {
			fmt.Println("Agent finished.")
			break
		}

		result := registry.Execute(*call)
		fmt.Println("[tool result]", result.Output)
		ctx.AddUser(fmt.Sprintf("Tool result (%s): %s", result.Tool, result.Output))
	}
}
