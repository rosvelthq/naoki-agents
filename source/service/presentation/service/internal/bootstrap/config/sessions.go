package config

import (
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type SessionsConfig struct {
	Enabled                   bool
	DefaultModel              string
	MaxHistoryTokens          int
	MaxHistoryMessages        int
	MaxMinutesLease           int
	MaxIterations             int
	MaxMinutesTimeout         int
	EnvTTLHours               int
	WorklogSnapshotEveryNTurns int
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
	maxMinutesLease, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_LEASE").PositiveDefault(10)
	if err != nil {
		return SessionsConfig{}, err
	}
	maxIter, err := env.GetInt("INTERNAL:SESSIONS:MAX_ITERATIONS").PositiveDefault(200)
	if err != nil {
		return SessionsConfig{}, err
	}
	maxMinutesTimeout, err := env.GetInt("INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT").PositiveDefault(10)
	if err != nil {
		return SessionsConfig{}, err
	}
	envTTLHours, err := env.GetInt("INTERNAL:SESSIONS:ENV_TTL_HOURS").PositiveDefault(6)
	if err != nil {
		return SessionsConfig{}, err
	}
	snapshotEvery, err := env.GetInt("INTERNAL:SESSIONS:WORKLOG_SNAPSHOT_EVERY_N_TURNS").PositiveDefault(3)
	if err != nil {
		return SessionsConfig{}, err
	}
	return SessionsConfig{
		Enabled:                    env.GetBool("INTERNAL:SESSIONS:ENABLED").Default(false),
		DefaultModel:               env.GetString("INTERNAL:SESSIONS:DEFAULT_MODEL").Default(""),
		MaxHistoryTokens:           maxHistoryTokens,
		MaxHistoryMessages:         maxHistoryMessages,
		MaxMinutesLease:            maxMinutesLease,
		MaxIterations:              maxIter,
		MaxMinutesTimeout:          maxMinutesTimeout,
		EnvTTLHours:                envTTLHours,
		WorklogSnapshotEveryNTurns: snapshotEvery,
	}, nil
}
