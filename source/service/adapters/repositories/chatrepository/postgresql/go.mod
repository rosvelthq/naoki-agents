module naokiagents/service/adapters/repositories/chatrepository/postgresql

go 1.25.0

require (
	naokiagents/service/adapters/repositories/conversationsbridge v0.0.0
	naokiagents/service/core/application/services/currentorganization v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/conversations v0.0.0
)

require naokiagents/platform/llm v0.0.0 // indirect

replace (
	naokiagents/service/adapters/repositories/conversationsbridge => ../../conversationsbridge
	naokiagents/service/core/application/services/currentorganization => ../../../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../../../core/domain
	naokiagents/service/core/ports => ../../../../core/ports
	naokiagents/services/conversations => ../../../../../services/conversations
)

replace naokiagents/services/ecosystem => ../../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../../platform/llm
