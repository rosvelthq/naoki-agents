module naokiagents/services/agentruntime/tools

go 1.25.0

require (
	naokiagents/platform/llm v0.0.0
	naokiagents/platform/safenet v0.0.0
	naokiagents/services/agentruntime v0.0.0
	naokiagents/services/ecosystem v0.0.0
)

replace naokiagents/platform/llm => ../../../platform/llm

replace naokiagents/platform/safenet => ../../../platform/safenet

replace naokiagents/services/agentruntime => ..

replace naokiagents/services/ecosystem => ../../ecosystem
