module naokiagents/services/llm/providers/gemini

go 1.25.0

require (
	golang.org/x/oauth2 v0.35.0
	naokiagents/platform/llm v0.0.0
	naokiagents/platform/retry v0.0.0
)

replace (
	naokiagents/platform/llm => ../../../../platform/llm
	naokiagents/platform/retry => ../../../../platform/retry
)

require cloud.google.com/go/compute/metadata v0.3.0 // indirect
