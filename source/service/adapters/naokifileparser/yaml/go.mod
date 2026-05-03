module naokiagents/service/adapters/naokifileparser/yaml

go 1.23

require (
	gopkg.in/yaml.v3 v3.0.1
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)
