// Package deepseek is the DeepSeek adapter for the [output.LLMAgent]
// port — multi-turn, tool-using completion. Sibling of
// adapters/llmclient/deepseek (single-turn, no tools); the two share
// configuration shape but not transport types because tool-use plumbing
// would force the single-turn callers to know about a feature they
// never use.
//
// v1 ships only the DeepSeek provider — the same one EVALUATION /
// DECOMPOSITION already use; sharing API key + base URL is convenient,
// but the wire types diverge (DeepSeek's tools use the OpenAI-compatible
// function-calling shape).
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
		DefaultModel:   "deepseek-v4-pro",
		Timeout:        10 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}

// ConfigFromEnv builds a Config from NAOKI_DEEPSEEK_AGENT_* env vars
// layered on top of [DefaultConfig], falling back to NAOKI_DEEPSEEK_*
// for the API key + base URL so a single set of credentials drives both
// the LLMClient and LLMAgent adapters. Returns the config and a bool
// indicating whether an API key was found.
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
