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

	// StateModel is the session state keeper's model (one cheap call per
	// turn). Empty → the background-work model (see wire), then the turn's.
	StateModel string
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
	// Coding-turn watchdog default 1h (not chat's 10m). Overridable via process
	// env or apv_entries (see LiveSessionsBudgets). Lease must cover the turn.
	maxMinutesTimeout, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT").PositiveDefault(60)
	if err != nil {
		return SessionsConfig{}, err
	}
	maxMinutesLease, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_LEASE").PositiveDefault(65)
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
		StateModel:              env.GetString("INTERNAL:SESSIONS:STATE_MODEL").Default(""),
	}, nil
}
