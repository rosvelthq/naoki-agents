module naokiagents/service/adapters/llmclient/deepseek

go 1.25.0

require (
	naokiagents/service/adapters/llmclient/openaicompat v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/retry v0.0.0
)

replace (
	naokiagents/service/adapters/llmclient/openaicompat => ../openaicompat
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/service/infrastructure/retry => ../../../infrastructure/retry
)

require (
	naokiagents/service/core/domain v0.0.0 // indirect
	naokiagents/services/ecosystem v0.0.0 // indirect
)

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/ecosystem => ../../../../services/ecosystem
