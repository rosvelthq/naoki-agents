package anthropic

import (
	"os"
	"time"
)

type Config struct {
	APIKey           string
	BaseURL          string
	DefaultModel     string
	AnthropicVersion string
	DefaultMaxTokens int
	// Timeout bounds each Complete or SendMessage call, including retries and
	// reading the response body. Non-positive values use the default.
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
}

func DefaultConfig() Config {
	return Config{
		BaseURL:          "https://api.anthropic.com",
		DefaultModel:     "claude-sonnet-4-6",
		AnthropicVersion: "2023-06-01",
		DefaultMaxTokens: 8192,
		Timeout:          5 * time.Minute,
		MaxRetries:       10,
		RetryBaseDelay:   500 * time.Millisecond,
		RetryMaxDelay:    32 * time.Second,
	}
}

func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = os.Getenv("EXTERNALS__ANTHROPIC__API_KEY")
	if v := os.Getenv("EXTERNALS__ANTHROPIC__BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("EXTERNALS__ANTHROPIC__MODEL"); v != "" {
		c.DefaultModel = v
	}
	return c, c.APIKey != ""
}
