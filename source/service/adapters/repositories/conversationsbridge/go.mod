module naokiagents/service/adapters/repositories/conversationsbridge

go 1.25.0

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/services/conversations v0.0.0
)

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/conversations => ../../../../services/conversations
