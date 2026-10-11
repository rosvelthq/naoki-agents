module naokiagents/service/adapters/vcsprovider/github

go 1.25.0

require (
	github.com/golang-jwt/jwt/v5 v5.2.2
	github.com/google/go-github/v68 v68.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require (
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	naokiagents/platform/llm v0.0.0 // indirect
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
