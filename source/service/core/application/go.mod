module naokiagents/service/core/application

go 1.25.0

require (
	naokiagents/service/core/application/services/currentorganization v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/ecosystem v0.0.0
)

replace (
	naokiagents/service/core/application/services/currentorganization => ./services/currentorganization
	naokiagents/service/core/domain => ../domain
	naokiagents/service/core/ports => ../ports
)

replace naokiagents/services/ecosystem => ../../../services/ecosystem
