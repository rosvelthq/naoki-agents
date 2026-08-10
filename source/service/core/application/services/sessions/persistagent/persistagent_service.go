// Package persistagent runs a focused agent loop that decides what dirty
// workspace changes to commit+push, ignore, or reject after a session turn.
package persistagent

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

type service struct {
	llm          output.LLMClient
	loop         agentloopsvc.AgentLoop
	model        string // optional env override (PERSIST_AGENT_MODEL)
	defaultModel string // SESSIONS DEFAULT_MODEL fallback
	timeout      time.Duration
	log          output.Logger
}

var _ interfaces.PersistAgentService = (*service)(nil)

// Deps wires the persist sub-agent. LLM and Loop are required.
type Deps struct {
	LLM          output.LLMClient
	Loop         agentloopsvc.AgentLoop
	Model        string // optional override; empty → turn model
	DefaultModel string // when Model and turn model are empty
	Timeout      time.Duration
	Logger       output.Logger
}

// NewService constructs a PersistAgentService. Panics when required deps are missing.
func NewService(d Deps) interfaces.PersistAgentService {
	if d.LLM == nil {
		panic("persistagent: llm client is required")
	}
	if d.Loop == nil {
		panic("persistagent: agent loop is required")
	}
	if d.Timeout <= 0 {
		d.Timeout = 5 * time.Minute
	}
	if d.Logger == nil {
		d.Logger = output.Discard
	}
	return &service{
		llm:          d.LLM,
		loop:         d.Loop,
		model:        d.Model,
		defaultModel: d.DefaultModel,
		timeout:      d.Timeout,
		log:          d.Logger,
	}
}
