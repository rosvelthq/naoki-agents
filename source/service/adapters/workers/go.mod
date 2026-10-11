module naokiagents/service/adapters/workers

go 1.25.0

require (
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require naokiagents/services/ecosystem v0.0.0

require (
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/platform/safenet v0.0.0 // indirect
	naokiagents/services/agentruntime v0.0.0 // indirect
	naokiagents/services/agentruntime/tools v0.0.0 // indirect
	naokiagents/services/conversations v0.0.0 // indirect
)

replace (
	naokiagents/platform/safenet => ../../../platform/safenet
	naokiagents/service/adapters/repositories/chatrepository/postgresql => ../repositories/chatrepository/postgresql
	naokiagents/service/adapters/repositories/conversationsbridge => ../repositories/conversationsbridge
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../repositories/ticketrepository/postgresql
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/application/services/currentorganization => ../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
	naokiagents/services/agentruntime/tools => ../../../services/agentruntime/tools
)

replace naokiagents/services/ecosystem => ../../../services/ecosystem

replace naokiagents/services/conversations => ../../../services/conversations

replace naokiagents/platform/llm => ../../../platform/llm

replace naokiagents/services/agentruntime => ../../../services/agentruntime
