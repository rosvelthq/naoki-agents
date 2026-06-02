package gemini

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
		BaseURL:        "https://generativelanguage.googleapis.com",
		DefaultModel:   "gemini-2.0-flash",
		Timeout:        5 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}

// ConfigFromEnv reads NAOKI_GEMINI_* with optional NAOKI_GEMINI_AGENT_*
// overrides for agent loops.
func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = firstNonEmpty(
		os.Getenv("NAOKI_GEMINI_AGENT_API_KEY"),
		os.Getenv("NAOKI_GEMINI_API_KEY"),
	)
	if v := firstNonEmpty(
		os.Getenv("NAOKI_GEMINI_AGENT_BASE_URL"),
		os.Getenv("NAOKI_GEMINI_BASE_URL"),
	); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("NAOKI_GEMINI_AGENT_MODEL"); v != "" {
		c.DefaultModel = v
	} else if v := os.Getenv("NAOKI_GEMINI_MODEL"); v != "" {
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
