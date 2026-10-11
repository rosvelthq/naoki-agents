package gemini

import (
	"os"
	"strings"
	"time"
)

type Config struct {
	APIKey       string
	BaseURL      string
	DefaultModel string
	// Project + Location select regional Vertex (Bearer). When both are set,
	// Express API-key mode is not used even if APIKey is present.
	Project  string
	Location string
	// AccessToken is a static Bearer for tests / short-lived inject.
	// Prefer TokenSource (ADC) in production regional mode.
	AccessToken string
	TokenSource TokenSource
	// Caps resolves thinking / request strategies by api-model id.
	Caps CapabilityResolver
	// Timeout bounds non-streaming Complete calls only. Streaming SendMessage
	// is bounded by the caller's context (agent wall clock), not this value.
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
}

func DefaultConfig() Config {
	return Config{
		// Vertex Express (Gemini Enterprise Agent Platform express mode).
		// AI Studio (generativelanguage.googleapis.com) is unsupported with Express keys.
		BaseURL:        "https://aiplatform.googleapis.com",
		DefaultModel:   "gemini-2.5-flash",
		Caps:           DefaultCapabilities,
		Timeout:        5 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}

func ConfigFromEnv() (Config, bool) {
	c := DefaultConfig()
	c.APIKey = os.Getenv("EXTERNALS__GEMINI__API_KEY")
	if v := os.Getenv("EXTERNALS__GEMINI__BASE_URL"); v != "" {
		c.BaseURL = v
	}
	if v := os.Getenv("EXTERNALS__GEMINI__MODEL"); v != "" {
		c.DefaultModel = v
	}
	if v := os.Getenv("EXTERNALS__GEMINI__DEFAULT_MODEL"); v != "" {
		c.DefaultModel = v
	}
	c.Project = os.Getenv("EXTERNALS__GEMINI__PROJECT")
	c.Location = os.Getenv("EXTERNALS__GEMINI__LOCATION")
	ok := c.APIKey != "" || (strings.TrimSpace(c.Project) != "" && strings.TrimSpace(c.Location) != "")
	return c, ok
}
