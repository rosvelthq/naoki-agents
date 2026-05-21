package deepseek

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
		BaseURL:        "https://api.deepseek.com",
		DefaultModel:   "deepseek-v4-flash",
		Timeout:        5 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}

// ConfigFromEnv reads NAOKI_DEEPSEEK_* with optional NAOKI_DEEPSEEK_AGENT_*
// overrides for model (execution / agent loops often use a different default).
func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = firstNonEmpty(
		os.Getenv("NAOKI_DEEPSEEK_AGENT_API_KEY"),
		os.Getenv("NAOKI_DEEPSEEK_API_KEY"),
	)
	if v := firstNonEmpty(
		os.Getenv("NAOKI_DEEPSEEK_AGENT_BASE_URL"),
		os.Getenv("NAOKI_DEEPSEEK_BASE_URL"),
	); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("NAOKI_DEEPSEEK_AGENT_MODEL"); v != "" {
		c.DefaultModel = v
	} else if v := os.Getenv("NAOKI_DEEPSEEK_MODEL"); v != "" {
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
