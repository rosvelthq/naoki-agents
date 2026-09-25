module naokiagents/service/adapters/imagesmoker/runtime

go 1.25.0

require (
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/ecosystem v0.0.0
	naokiagents/services/ecosystem/mock v0.0.0
)

replace (
	naokiagents/service/core/application => ../../../core/application
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/services/ecosystem/mock => ../../../../services/ecosystem/mock
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/service/core/application/services/currentorganization => ../../../core/application/services/currentorganization
