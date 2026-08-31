module naoki.tools/microvm/boot-smoke

go 1.25.0

require (
	naokiagents/service/adapters/environments/microvm v0.0.0
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

replace (
	naokiagents/service/adapters/environments/microvm => ../../../source/service/adapters/environments/microvm
	naokiagents/service/core/application => ../../../source/service/core/application
	naokiagents/service/core/application/services/currentorganization => ../../../source/service/core/application/services/currentorganization
	naokiagents/service/core/domain => ../../../source/service/core/domain
	naokiagents/service/core/ports => ../../../source/service/core/ports
)
