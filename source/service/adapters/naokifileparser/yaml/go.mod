module naokiagents/service/adapters/naokifileparser/yaml

go 1.25.0

require (
	gopkg.in/yaml.v3 v3.0.1
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require (
	github.com/kr/pretty v0.3.1 // indirect
	github.com/rogpeppe/go-internal v1.14.1 // indirect
	gopkg.in/check.v1 v1.0.0-20201130134442-10cb98267c6c // indirect
	naokiagents/platform/llm v0.0.0 // indirect
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
