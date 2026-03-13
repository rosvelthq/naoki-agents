package services

import "naokiagents/core/ports"

// llmPhaseRunner holds common fields for phases that call the LLM directly.
type llmPhaseRunner struct {
	llm     ports.LLMClient
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}

// agentPhaseRunner holds common fields for phases that use the agent loop.
type agentPhaseRunner struct {
	agent   *AgentRunner
	tools   ports.ToolProvider
	logger  ports.Logger
	config  PhaseConfig
	llmOpts ports.LLMOptions
}
