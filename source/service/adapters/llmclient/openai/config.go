package openai

import (
	"os"
	"time"
)

type Config struct {
	APIKey       string
	BaseURL      string
	DefaultModel string
	// Timeout bounds each Complete or SendMessage call, including retries and
	// reading the response body. Non-positive values use the default.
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

func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = os.Getenv("EXTERNALS__OPENAI__API_KEY")
	if v := os.Getenv("EXTERNALS__OPENAI__BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("EXTERNALS__OPENAI__MODEL"); v != "" {
		c.DefaultModel = v
	}
	return c, c.APIKey != ""
}
