module naokiagents/service/adapters/llmclient/deepseek

go 1.23.0

require (
	naokiagents/service/adapters/llmclient/openaicompat v0.0.0
	naokiagents/service/adapters/llmclient/retry v0.0.0
	naokiagents/service/core/ports v0.0.0
)

replace (
	naokiagents/service/adapters/llmclient/openaicompat => ../openaicompat
	naokiagents/service/adapters/llmclient/retry => ../retry
	naokiagents/service/core/ports => ../../../core/ports
)

require naokiagents/service/core/domain v0.0.0 // indirect

replace naokiagents/service/core/domain => ../../../core/domain
