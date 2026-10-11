module naokiagents/service/adapters/logging/cloudwatch

go 1.25.0

require (
	github.com/aws/aws-sdk-go-v2 v1.36.3
	github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs v1.45.4
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require (
	github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream v1.6.7 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.3.27 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.6.27 // indirect
	github.com/aws/smithy-go v1.22.2 // indirect
	naokiagents/platform/llm v0.0.0 // indirect
)

replace (
	naokiagents/service/core/domain => ../../../core/domain
	naokiagents/service/core/ports => ../../../core/ports
)

replace naokiagents/services/ecosystem => ../../../../services/ecosystem

replace naokiagents/platform/llm => ../../../../platform/llm
