package hatsu1

import "time"

type Config struct {
	Model          string
	MaxIterations  int
	MaxToolRetries int
	LLMTimeout     time.Duration
	ToolTimeout    time.Duration
	OverallTimeout time.Duration
	TokenBudget    int64
}

func DefaultConfig() Config {
	return Config{
		Model:          "deepseek-chat",
		MaxIterations:  50,
		MaxToolRetries: 3,
		LLMTimeout:     2 * time.Minute,
		ToolTimeout:    30 * time.Second,
		OverallTimeout: 30 * time.Minute,
		TokenBudget:    500_000,
	}
}
