// Package deepseek is the DeepSeek adapter for the [output.LLMClient] port.
//
// It is deliberately narrow: single-turn Complete only, no tool calls, no
// streaming. Richer features live in follow-up work (plan 08+) — keeping
// the v1 surface small means the adapter is a ~150-line HTTP wrapper that
// is easy to test and easy to swap for Anthropic or OpenAI later.
package deepseek

import (
	"os"
	"time"
)

// Config is the adapter's configuration. Populate from env via
// [ConfigFromEnv] or construct manually in tests.
type Config struct {
	APIKey         string
	BaseURL        string
	DefaultModel   string
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
}

// DefaultConfig returns the DeepSeek public endpoint defaults.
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

// ConfigFromEnv builds a Config from NAOKI_DEEPSEEK_* environment
// variables layered on top of [DefaultConfig]. Returns the config and
// a bool indicating whether an API key was found (callers typically
// refuse to construct the client without one).
func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = os.Getenv("NAOKI_DEEPSEEK_API_KEY")
	if v := os.Getenv("NAOKI_DEEPSEEK_BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("NAOKI_DEEPSEEK_MODEL"); v != "" {
		c.DefaultModel = v
	}
	return c, c.APIKey != ""
}
