module naokiagents/service/adapters/environments/awslambda

go 1.25.0

require naokiagents/service/core/ports v0.0.0

require naokiagents/services/ecosystem v0.0.0 // indirect

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem
