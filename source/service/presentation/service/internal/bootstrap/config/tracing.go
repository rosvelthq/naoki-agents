package config

import (
	"fmt"
	"time"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

// TracingConfig gates the LLM exchange trace: the record of what each model was
// asked and what it answered, kept so a thread that went wrong can be explained
// instead of guessed at.
//
// It is off by default and deliberately environment-scoped rather than a product
// setting, because an exchange carries the assembled system prompt and the raw
// model answer — the most sensitive material the agent loop handles. There are
// environments where keeping that is the right call and environments where it is
// not, and that is a deployment decision, not a tenant's.
//
// Off is free, not merely inert: with the flag down no recorder is built, the
// loop is never wrapped, and the engine never assembles a payload (see
// agentloop.TraceExchanges).
type TracingConfig struct {
	LLMExchanges bool
	// LLMExchangeRetention is how long a trace survives. It is a ceiling on the
	// liability, so it is validated rather than clamped silently: a deployment
	// that asks for a year of raw prompts should fail to boot, not get one.
	LLMExchangeRetention time.Duration
	// LLMExchangeSweepInterval is how often expired rows are actually deleted.
	LLMExchangeSweepInterval time.Duration
}

// maxLLMExchangeRetentionHours bounds how long traces may be configured to live.
// A debugging trace is useful for as long as an incident is open; past that it is
// only a store of prompts and answers waiting to be leaked.
const maxLLMExchangeRetentionHours = 24 * 14

func loadTracing() (TracingConfig, error) {
	retentionHours, err := env.GetInt("INTERNAL:TRACING:LLM_EXCHANGE_RETENTION_HOURS").PositiveDefault(72)
	if err != nil {
		return TracingConfig{}, err
	}
	if retentionHours > maxLLMExchangeRetentionHours {
		return TracingConfig{}, fmt.Errorf("%s (%d) must be <= %d hours: LLM exchange traces hold assembled system prompts and raw model answers",
			env.ResolveKey("INTERNAL:TRACING:LLM_EXCHANGE_RETENTION_HOURS"), retentionHours, maxLLMExchangeRetentionHours)
	}
	sweepMinutes, err := env.GetInt("INTERNAL:TRACING:LLM_EXCHANGE_SWEEP_MINUTES").PositiveDefault(10)
	if err != nil {
		return TracingConfig{}, err
	}
	return TracingConfig{
		LLMExchanges:             env.GetBool("INTERNAL:TRACING:LLM_EXCHANGES").Default(false),
		LLMExchangeRetention:     time.Duration(retentionHours) * time.Hour,
		LLMExchangeSweepInterval: time.Duration(sweepMinutes) * time.Minute,
	}, nil
}
