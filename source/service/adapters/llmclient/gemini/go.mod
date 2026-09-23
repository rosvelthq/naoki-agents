module naokiagents/service/adapters/llmclient/gemini

go 1.25.0

require (
	golang.org/x/oauth2 v0.35.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/retry v0.0.0
)

replace (
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/service/infrastructure/retry => ../../../infrastructure/retry
)

require (
	cloud.google.com/go/compute/metadata v0.3.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
	naokiagents/services/ecosystem v0.0.0 // indirect
)

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/ecosystem => ../../../../services/ecosystem
