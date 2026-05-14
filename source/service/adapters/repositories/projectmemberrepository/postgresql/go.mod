module naokiagents/service/adapters/repositories/projectmemberrepository/postgresql

go 1.23

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require github.com/DATA-DOG/go-sqlmock v1.5.2 // indirect

replace (
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
)
