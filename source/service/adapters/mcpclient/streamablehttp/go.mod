module naokiagents/service/adapters/mcpclient/streamablehttp

go 1.25.0

require (
	github.com/modelcontextprotocol/go-sdk v1.6.1
	naokiagents/service/core/ports v0.0.0
)

replace naokiagents/service/core/ports => ../../../core/ports

require (
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sys v0.41.0 // indirect
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/service/core/domain v0.0.0 // indirect
)

replace naokiagents/service/core/domain => ../../../core/domain

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
