module naokiagents/services/llm

go 1.25.0

require (
	naokiagents/platform/llm v0.0.0
	naokiagents/services/llm/providers/anthropic v0.0.0
	naokiagents/services/llm/providers/deepseek v0.0.0
	naokiagents/services/llm/providers/gemini v0.0.0
	naokiagents/services/llm/providers/mock v0.0.0
	naokiagents/services/llm/providers/openai v0.0.0
)

require (
	cloud.google.com/go/compute/metadata v0.3.0 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	naokiagents/platform/retry v0.0.0 // indirect
	naokiagents/services/llm/providers/openaicompat v0.0.0 // indirect
)

replace (
	naokiagents/platform/llm => ../../platform/llm
	naokiagents/platform/retry => ../../platform/retry
	naokiagents/services/llm/providers/anthropic => ./providers/anthropic
	naokiagents/services/llm/providers/deepseek => ./providers/deepseek
	naokiagents/services/llm/providers/gemini => ./providers/gemini
	naokiagents/services/llm/providers/mock => ./providers/mock
	naokiagents/services/llm/providers/openai => ./providers/openai
	naokiagents/services/llm/providers/openaicompat => ./providers/openaicompat
)
