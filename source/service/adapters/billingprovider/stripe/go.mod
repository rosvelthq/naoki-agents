module naokiagents/service/adapters/billingprovider/stripe

go 1.25.0

require (
	github.com/stripe/stripe-go/v82 v82.5.1
	naokiagents/service/core/ports v0.0.0
)

replace naokiagents/service/core/ports => ../../../core/ports

require (
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
)

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
