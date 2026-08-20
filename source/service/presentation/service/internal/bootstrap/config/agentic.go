package config

import (
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type AgenticConfig struct {
	Enabled            bool
	DefaultModel       string
	MaxHistoryTokens   int
	MaxHistoryMessages int
	MaxIterations      int
	MaxMinutesTimeout  int
	MaxMinutesLease    int
}

func loadAgentic() (AgenticConfig, error) {
	maxHistoryTokens, err := env.GetInt("INTERNAL:AGENTIC:MAX_HISTORY_TOKENS").PositiveDefault(64_000)
	if err != nil {
		return AgenticConfig{}, err
	}
	maxHistoryMessages, err := env.GetInt("INTERNAL:AGENTIC:MAX_HISTORY_MESSAGES").PositiveDefault(200)
	if err != nil {
		return AgenticConfig{}, err
	}
	maxIter, err := env.GetInt("INTERNAL:AGENTIC:MAX_ITERATIONS").PositiveDefault(100)
	if err != nil {
		return AgenticConfig{}, err
	}
	// Same agent-first ceiling as sessions (6h / env TTL). Lease covers the turn.
	maxMinutesTimeout, err := env.GetInt("INTERNAL:AGENTIC:MAX_MINUTES_TIMEOUT").PositiveDefault(360)
	if err != nil {
		return AgenticConfig{}, err
	}
	maxMinutesLease, err := env.GetInt("INTERNAL:AGENTIC:MAX_MINUTES_LEASE").PositiveDefault(390)
	if err != nil {
		return AgenticConfig{}, err
	}
	if maxMinutesLease < maxMinutesTimeout {
		return AgenticConfig{}, fmt.Errorf("%s (%d) must be >= %s (%d)",
			env.ResolveKey("INTERNAL:AGENTIC:MAX_MINUTES_LEASE"), maxMinutesLease,
			env.ResolveKey("INTERNAL:AGENTIC:MAX_MINUTES_TIMEOUT"), maxMinutesTimeout)
	}
	return AgenticConfig{
		Enabled:            env.GetBool("INTERNAL:AGENTIC:ENABLED").Default(false),
		DefaultModel:       env.GetString("INTERNAL:AGENTIC:DEFAULT_MODEL").Default(""),
		MaxHistoryTokens:   maxHistoryTokens,
		MaxHistoryMessages: maxHistoryMessages,
		MaxIterations:      maxIter,
		MaxMinutesTimeout:  maxMinutesTimeout,
		MaxMinutesLease:    maxMinutesLease,
	}, nil
}
