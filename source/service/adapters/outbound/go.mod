module naokiagents/service/adapters/outbound

go 1.25.0

require (
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require naokiagents/services/ecosystem v0.0.0 // indirect

replace (
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/application/services/currentorganization => ../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
)

replace naokiagents/services/ecosystem => ../../../services/ecosystem
