package config

import (
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type SessionsConfig struct {
	Enabled            bool
	DefaultModel       string
	MaxHistoryTokens   int
	MaxHistoryMessages int
	MaxMinutesLease    int
	MaxIterations      int
	MaxMinutesTimeout  int
	EnvTTLHours        int

	// Persist sub-agent (optional overrides; empty → zero-config defaults).
	PersistAgentModel       string
	PersistAgentTimeoutMins int
}

func loadSessions() (SessionsConfig, error) {
	maxHistoryTokens, err := env.GetInt("INTERNAL:SESSIONS:MAX_HISTORY_TOKENS").PositiveDefault(64_000)
	if err != nil {
		return SessionsConfig{}, err
	}
	maxHistoryMessages, err := env.GetInt("INTERNAL:SESSIONS:MAX_HISTORY_MESSAGES").PositiveDefault(200)
	if err != nil {
		return SessionsConfig{}, err
	}
	// Agent-first safety ceiling: aligned with default env TTL (6h), not chat.
	// Lease must cover the turn. Durable turn / client-independent runtime is a
	// follow-up; this only stops killing long autonomous work at 10–30 minutes.
	maxMinutesTimeout, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT").PositiveDefault(360)
	if err != nil {
		return SessionsConfig{}, err
	}
	maxMinutesLease, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_LEASE").PositiveDefault(390)
	if err != nil {
		return SessionsConfig{}, err
	}
	if maxMinutesLease < maxMinutesTimeout {
		return SessionsConfig{}, fmt.Errorf("%s (%d) must be >= %s (%d)",
			env.ResolveKey("INTERNAL:SESSIONS:MAX_MINUTES_LEASE"), maxMinutesLease,
			env.ResolveKey("INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT"), maxMinutesTimeout)
	}
	maxIter, err := env.GetInt("INTERNAL:SESSIONS:MAX_ITERATIONS").PositiveDefault(200)
	if err != nil {
		return SessionsConfig{}, err
	}
	envTTLHours, err := env.GetInt("INTERNAL:SESSIONS:ENV_TTL_HOURS").PositiveDefault(6)
	if err != nil {
		return SessionsConfig{}, err
	}
	persistTimeout, err := env.GetInt("INTERNAL:SESSIONS:PERSIST_AGENT_TIMEOUT_MINS").PositiveDefault(5)
	if err != nil {
		return SessionsConfig{}, err
	}
	return SessionsConfig{
		Enabled:                 env.GetBool("INTERNAL:SESSIONS:ENABLED").Default(false),
		DefaultModel:            env.GetString("INTERNAL:SESSIONS:DEFAULT_MODEL").Default(""),
		MaxHistoryTokens:        maxHistoryTokens,
		MaxHistoryMessages:      maxHistoryMessages,
		MaxMinutesLease:         maxMinutesLease,
		MaxIterations:           maxIter,
		MaxMinutesTimeout:       maxMinutesTimeout,
		EnvTTLHours:             envTTLHours,
		PersistAgentModel:       env.GetString("INTERNAL:SESSIONS:PERSIST_AGENT_MODEL").Default(""),
		PersistAgentTimeoutMins: persistTimeout,
	}, nil
}
