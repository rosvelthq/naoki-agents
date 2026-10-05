module naokiagents/service/adapters/jobqueue/jobmachine

go 1.25.0

require (
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/services/jobmachine v0.0.0
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
	naokiagents/services/jobmachine => ../../../../services/jobmachine
)
