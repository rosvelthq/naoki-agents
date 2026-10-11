module naokiagents/service/adapters/repositories/naokifilethreadrepository/postgresql

go 1.23

require (
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require naokiagents/service/core/domain v0.0.0 // indirect

replace (
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
)
