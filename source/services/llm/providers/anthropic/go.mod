module naokiagents/services/llm/providers/anthropic

go 1.25.0

require (
	naokiagents/platform/llm v0.0.0
	naokiagents/platform/retry v0.0.0
)

replace (
	naokiagents/platform/llm => ../../../../platform/llm
	naokiagents/platform/retry => ../../../../platform/retry
)
