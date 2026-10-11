module naokiagents/service/adapters/logging/slog

go 1.25.0

require naokiagents/service/core/ports v0.0.0

require (
	golang.org/x/term v0.41.0
	naokiagents/service/core/domain v0.0.0
)

require (
	golang.org/x/sys v0.42.0 // indirect
	naokiagents/platform/llm v0.0.0 // indirect
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
