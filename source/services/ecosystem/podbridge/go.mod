module naokiagents/services/ecosystem/podbridge

go 1.25.0

require naokiagents/services/ecosystem v0.0.0

replace (
	naokiagents/service/core/domain => ../../../service/core/domain
	naokiagents/service/core/ports => ../../../service/core/ports
	naokiagents/services/ecosystem => ..
)
