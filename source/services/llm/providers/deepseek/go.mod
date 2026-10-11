module naokiagents/services/llm/providers/deepseek

go 1.25.0

require (
	naokiagents/platform/llm v0.0.0
	naokiagents/platform/retry v0.0.0
	naokiagents/services/llm/providers/openaicompat v0.0.0
)

replace (
	naokiagents/platform/llm => ../../../../platform/llm
	naokiagents/platform/retry => ../../../../platform/retry
	naokiagents/services/llm/providers/openaicompat => ../openaicompat
)
