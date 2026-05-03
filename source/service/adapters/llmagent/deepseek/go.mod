module naokiagents/service/adapters/llmagent/deepseek

go 1.23

require (
	naokiagents/service/adapters/llmclient/retry v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require naokiagents/service/core/domain v0.0.0 // indirect

replace (
	naokiagents/service/adapters/llmclient/retry => ../../llmclient/retry
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)
