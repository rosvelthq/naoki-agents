module codara/presentation

go 1.25.1

require (
	codara/adapters/anthropic v0.0.0
	codara/adapters/claudecode v0.0.0
	codara/adapters/gemini v0.0.0
	codara/adapters/lsp v0.0.0
	codara/adapters/mcp v0.0.0
	codara/adapters/mock v0.0.0
	codara/adapters/ollama v0.0.0
	codara/adapters/system v0.0.0
	codara/core v0.0.0
)

require github.com/bmatcuk/doublestar/v4 v4.6.1 // indirect

replace (
	codara/adapters/anthropic => ../adapters/anthropic
	codara/adapters/claudecode => ../adapters/claudecode
	codara/adapters/gemini => ../adapters/gemini
	codara/adapters/lsp => ../adapters/lsp
	codara/adapters/mcp => ../adapters/mcp
	codara/adapters/mock => ../adapters/mock
	codara/adapters/ollama => ../adapters/ollama
	codara/adapters/system => ../adapters/system
	codara/core => ../core
)
