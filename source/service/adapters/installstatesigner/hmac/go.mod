module naokiagents/service/adapters/installstatesigner/hmac

go 1.25.0

require naokiagents/service/core/ports v0.0.0

require (
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
