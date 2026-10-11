module naokiagents/service/adapters/repositories/sessionstaterepository/postgresql

go 1.25.0

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require github.com/lib/pq v1.10.9

require naokiagents/platform/llm v0.0.0 // indirect

replace (
	naokiagents/service/core/application/services/currentorganization => ../../../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
)

replace naokiagents/services/ecosystem => ../../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../../platform/llm
