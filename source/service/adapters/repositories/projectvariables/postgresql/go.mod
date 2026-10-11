module naokiagents/service/adapters/repositories/projectvariables/postgresql

go 1.25.0

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/application/services/currentorganization v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require naokiagents/platform/llm v0.0.0 // indirect

replace (
	naokiagents/platform/safenet => ../../../../../platform/safenet
	naokiagents/service/adapters/repositories/chatrepository/postgresql => ../../chatrepository/postgresql
	naokiagents/service/adapters/repositories/conversationsbridge => ../../conversationsbridge
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../ticketrepository/postgresql
	naokiagents/service/core/application => ../../../../core/application
	naokiagents/service/core/application/services/currentorganization => ../../../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../../../infrastructure/postgresql
	naokiagents/services/agentruntime/tools => ../../../../../services/agentruntime/tools
)

replace naokiagents/services/ecosystem => ../../../../../services/ecosystem

replace naokiagents/services/conversations => ../../../../../services/conversations

replace naokiagents/platform/llm => ../../../../../platform/llm

replace naokiagents/services/agentruntime => ../../../../../services/agentruntime
