module naokiagents/service/adapters/webfetch/readability

go 1.25.0

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require (
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/platform/safenet v0.0.0 // indirect
)

replace naokiagents/service/core/ports => ../../../core/ports

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm

replace naokiagents/platform/safenet => ../../../../platform/safenet
