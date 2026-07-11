module naokiagents/service/adapters/repositories/sessionstaterepository/postgresql

go 1.23

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

replace (
	naokiagents/service/core/application/services/currentorganization => ../../../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
)
