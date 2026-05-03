module naokiagents/service/adapters/agenticloop/hatsu

go 1.23

require (
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

replace (
	naokiagents/service/core/application => ../../../core/application
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)
