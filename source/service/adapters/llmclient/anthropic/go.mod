module naokiagents/service/adapters/llmclient/anthropic

go 1.23

require (
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/adapters/llmclient/retry v0.0.0
)

replace (
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/service/adapters/llmclient/retry => ../retry
)

require naokiagents/service/core/domain v0.0.0 // indirect

replace naokiagents/service/core/domain => ../../../core/domain
