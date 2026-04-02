package openai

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
		BaseURL:      "https://api.openai.com/v1",
		DefaultModel: "gpt-4o",
		Models: map[string]string{
			"light":  "gpt-4o-mini",
			"medium": "gpt-4o",
			"heavy":  "o3",
		},
		Timeout:        2 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}
