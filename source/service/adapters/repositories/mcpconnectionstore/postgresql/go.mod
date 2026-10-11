module naokiagents/service/adapters/repositories/mcpconnectionstore/postgresql

go 1.25.0

require (
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

replace (
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
)

require (
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
)

replace naokiagents/service/core/domain => ../../../../core/domain

replace naokiagents/services/ecosystem => ../../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../../platform/llm
