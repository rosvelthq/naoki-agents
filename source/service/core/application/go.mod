module naokiagents/service/core/application

go 1.23

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

replace (
	naokiagents/service/core/domain => ../domain
	naokiagents/service/core/ports => ../ports
)
