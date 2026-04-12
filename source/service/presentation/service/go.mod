module naokiagents/service/presentation/service

go 1.25.0

require (
	github.com/jackc/pgx/v5 v5.9.1
	naokiagents/service/adapters/authprovider/supabase v0.0.0
	naokiagents/service/adapters/httpapi/platform v0.0.0
	naokiagents/service/adapters/repositories/accountrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/organizationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/projectrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql v0.0.0
	naokiagents/service/adapters/txmanager/postgresql v0.0.0
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	golang.org/x/sync v0.17.0 // indirect
	golang.org/x/text v0.29.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
)

replace (
	naokiagents/service/adapters/authprovider/supabase => ../../adapters/authprovider/supabase
	naokiagents/service/adapters/httpapi/platform => ../../adapters/httpapi/platform
	naokiagents/service/adapters/repositories/accountrepository/postgresql => ../../adapters/repositories/accountrepository/postgresql
	naokiagents/service/adapters/repositories/organizationrepository/postgresql => ../../adapters/repositories/organizationrepository/postgresql
	naokiagents/service/adapters/repositories/projectrepository/postgresql => ../../adapters/repositories/projectrepository/postgresql
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../adapters/repositories/ticketrepository/postgresql
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql => ../../adapters/repositories/tickettrackerrepository/postgresql
	naokiagents/service/adapters/txmanager/postgresql => ../../adapters/txmanager/postgresql
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
)
