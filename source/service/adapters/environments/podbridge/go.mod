module naokiagents/service/adapters/environments/podbridge

go 1.25.0

require (
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/ecosystem v0.0.0
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/services/ecosystem => ../../../../services/ecosystem
)
