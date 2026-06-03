package openai

import (
	"os"
	"time"
)

type Config struct {
	APIKey         string
	BaseURL        string
	DefaultModel   string
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
}

func DefaultConfig() Config {
	return Config{
		BaseURL:        "https://api.openai.com/v1",
		DefaultModel:   "gpt-4o",
		Timeout:        5 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}

// ConfigFromEnv reads NAOKI_OPENAI_* with optional NAOKI_OPENAI_AGENT_*
// overrides for agent loops.
func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = firstNonEmpty(
		os.Getenv("NAOKI_OPENAI_AGENT_API_KEY"),
		os.Getenv("NAOKI_OPENAI_API_KEY"),
	)
	if v := firstNonEmpty(
		os.Getenv("NAOKI_OPENAI_AGENT_BASE_URL"),
		os.Getenv("NAOKI_OPENAI_BASE_URL"),
	); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("NAOKI_OPENAI_AGENT_MODEL"); v != "" {
		c.DefaultModel = v
	} else if v := os.Getenv("NAOKI_OPENAI_MODEL"); v != "" {
		c.DefaultModel = v
	}
	return c, c.APIKey != ""
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
