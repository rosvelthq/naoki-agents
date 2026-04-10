package anthropic

import "time"

type Config struct {
	APIKey         string
	BaseURL        string
	DefaultModel   string
	Models         map[string]string // model tier → model name
	Timeout        time.Duration
	MaxRetries     int
	RetryBaseDelay time.Duration
	RetryMaxDelay  time.Duration
}

func DefaultConfig() Config {
	return Config{
		BaseURL:      "https://api.anthropic.com",
		DefaultModel: "claude-sonnet-4-20250514",
		Models: map[string]string{
			"light":  "claude-haiku-3-5-20241022",
			"medium": "claude-sonnet-4-20250514",
			"heavy":  "claude-opus-4-20250514",
		},
		Timeout:        2 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}
