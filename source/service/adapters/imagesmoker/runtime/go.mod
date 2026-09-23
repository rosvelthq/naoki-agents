module naokiagents/service/adapters/imagesmoker/runtime

go 1.25.0

require (
	naokiagents/service/adapters/environments/mock v0.0.0
	naokiagents/service/adapters/environments/podbridge v0.0.0-00010101000000-000000000000
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/ecosystem v0.0.0
)

replace (
	naokiagents/service/adapters/environments/mock => ../../environments/mock
	naokiagents/service/core/application => ../../../core/application
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/service/adapters/environments/podbridge => ../../environments/podbridge

replace naokiagents/service/core/application/services/currentorganization => ../../../core/application/services/currentorganization
