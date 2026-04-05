package muttsu1

import (
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// llmPhaseRunner holds common fields for phases that call the LLM directly.
type llmPhaseRunner struct {
	llm     output.LLMClient
	logger  output.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

// agentPhaseRunner holds common fields for phases that use the agent loop.
type agentPhaseRunner struct {
	agent   *AgentRunner
	tools   output.ToolProvider
	logger  output.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}
