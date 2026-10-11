module naokiagents/service/core/application

go 1.25.0

require (
	github.com/lib/pq v1.12.3
	naokiagents/service/core/application/services/currentorganization v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/agentruntime v0.0.0
	naokiagents/services/agentruntime/tools v0.0.0
	naokiagents/services/conversations v0.0.0
	naokiagents/services/ecosystem v0.0.0
)

require naokiagents/platform/llm v0.0.0

require naokiagents/platform/safenet v0.0.0 // indirect

replace (
	naokiagents/service/adapters/repositories/chatrepository/postgresql => ../../adapters/repositories/chatrepository/postgresql
	naokiagents/service/adapters/repositories/conversationsbridge => ../../adapters/repositories/conversationsbridge
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../adapters/repositories/ticketrepository/postgresql
	naokiagents/service/core/application/services/currentorganization => ./services/currentorganization
	naokiagents/service/core/domain => ../domain
	naokiagents/service/core/ports => ../ports
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
)

replace naokiagents/services/ecosystem => ../../../services/ecosystem

replace naokiagents/services/conversations => ../../../services/conversations

replace naokiagents/platform/llm => ../../../platform/llm

replace naokiagents/platform/safenet => ../../../platform/safenet

replace naokiagents/services/agentruntime => ../../../services/agentruntime

replace naokiagents/services/agentruntime/tools => ../../../services/agentruntime/tools
