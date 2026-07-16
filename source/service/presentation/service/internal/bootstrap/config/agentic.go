package config

import (
	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

type AgenticConfig struct {
	Enabled            bool
	DefaultModel       string
	MaxHistoryTokens   int
	MaxHistoryMessages int
	MaxIterations      int
	MaxMinutesTimeout  int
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
	maxMinutesTimeout, err := env.GetInt("INTERNAL:AGENTIC:MAX_MINUTES_TIMEOUT").PositiveDefault(10)
	if err != nil {
		return AgenticConfig{}, err
	}
	return AgenticConfig{
		Enabled:            env.GetBool("INTERNAL:AGENTIC:ENABLED").Default(false),
		DefaultModel:       env.GetString("INTERNAL:AGENTIC:DEFAULT_MODEL").Default(""),
		MaxHistoryTokens:   maxHistoryTokens,
		MaxHistoryMessages: maxHistoryMessages,
		MaxIterations:      maxIter,
		MaxMinutesTimeout:  maxMinutesTimeout,
	}, nil
}
