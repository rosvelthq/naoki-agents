module naokiagents/service/adapters/logging/postgres

go 1.25.0

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	naokiagents/service/core/ports v0.0.0
)

require naokiagents/service/core/domain v0.0.0

require naokiagents/platform/llm v0.0.0 // indirect

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
