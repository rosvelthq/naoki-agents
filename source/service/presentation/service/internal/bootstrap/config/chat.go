package config

import (
	"fmt"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type ChatConfig struct {
	Enabled            bool
	DefaultModel       string
	MaxHistoryTokens   int
	MaxHistoryMessages int
	MaxMinutesLease    int
	MaxIterations      int
	MaxMinutesTimeout  int
}

func loadChat() (ChatConfig, error) {
	maxHistoryTokens, err := env.GetInt("INTERNAL:CHAT:MAX_HISTORY_TOKENS").PositiveDefault(64_000)
	if err != nil {
		return ChatConfig{}, err
	}
	maxHistoryMessages, err := env.GetInt("INTERNAL:CHAT:MAX_HISTORY_MESSAGES").PositiveDefault(200)
	if err != nil {
		return ChatConfig{}, err
	}
	// Chat stays a shorter interactive Q&A surface (not a coding workspace turn).
	maxMinutesTimeout, err := env.GetInt("INTERNAL:CHAT:MAX_MINUTES_TIMEOUT").PositiveDefault(10)
	if err != nil {
		return ChatConfig{}, err
	}
	maxMinutesLease, err := env.GetInt("INTERNAL:CHAT:MAX_MINUTES_LEASE").PositiveDefault(10)
	if err != nil {
		return ChatConfig{}, err
	}
	if maxMinutesLease < maxMinutesTimeout {
		return ChatConfig{}, fmt.Errorf("%s (%d) must be >= %s (%d)",
			env.ResolveKey("INTERNAL:CHAT:MAX_MINUTES_LEASE"), maxMinutesLease,
			env.ResolveKey("INTERNAL:CHAT:MAX_MINUTES_TIMEOUT"), maxMinutesTimeout)
	}
	maxIter, err := env.GetInt("INTERNAL:CHAT:MAX_ITERATIONS").PositiveDefault(200)
	if err != nil {
		return ChatConfig{}, err
	}
	return ChatConfig{
		Enabled:            env.GetBool("INTERNAL:CHAT:ENABLED").Default(false),
		DefaultModel:       env.GetString("INTERNAL:CHAT:DEFAULT_MODEL").Default(""),
		MaxHistoryTokens:   maxHistoryTokens,
		MaxHistoryMessages: maxHistoryMessages,
		MaxMinutesLease:    maxMinutesLease,
		MaxIterations:      maxIter,
		MaxMinutesTimeout:  maxMinutesTimeout,
	}, nil
}
