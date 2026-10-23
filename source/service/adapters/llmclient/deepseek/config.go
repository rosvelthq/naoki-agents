package deepseek

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	APIKey       string
	BaseURL      string
	DefaultModel string
	// Project + Location with no APIKey select Vertex MaaS (global only).
	Project  string
	Location string
	// TokenSource supplies a fresh OAuth bearer per request, wired from Gemini ADC at bootstrap.
	TokenSource func() (string, error)
	// ReasoningDefault resolves the catalog default level by Naoki model id.
	ReasoningDefault func(string) string
	// Timeout bounds each Complete or SendMessage call, including retries and
	// reading the response body. Non-positive values use the default.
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

// ConfigFromEnv reads EXTERNALS:DEEPSEEK:* (EXTERNALS__DEEPSEEK__*).
func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = os.Getenv("EXTERNALS__DEEPSEEK__API_KEY")
	if v := os.Getenv("EXTERNALS__DEEPSEEK__BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("EXTERNALS__DEEPSEEK__MODEL"); v != "" {
		c.DefaultModel = v
	}
	if v := os.Getenv("EXTERNALS__DEEPSEEK__DEFAULT_MODEL"); v != "" {
		c.DefaultModel = v
	}
	c.Project = strings.TrimSpace(os.Getenv("EXTERNALS__DEEPSEEK__PROJECT"))
	c.Location = strings.TrimSpace(os.Getenv("EXTERNALS__DEEPSEEK__LOCATION"))
	return c, c.APIKey != "" || (c.Project != "" && c.Location != "")
}

func (c Config) vertexMode() bool {
	return c.APIKey == "" && c.Project != "" && c.Location != ""
}
