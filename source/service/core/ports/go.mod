module naokiagents/service/core/ports

go 1.25.0

require naokiagents/service/core/domain v0.0.0

replace naokiagents/service/core/domain => ../domain

replace naokiagents/services/ecosystem => ../../../services/ecosystem

replace naokiagents/platform/llm => ../../../platform/llm

require naokiagents/platform/llm v0.0.0
