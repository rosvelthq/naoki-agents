package deepseek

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
		BaseURL:      "https://api.deepseek.com",
		DefaultModel: "deepseek-chat",
		Models: map[string]string{
			"light":  "deepseek-chat",
			"medium": "deepseek-chat",
			"heavy":  "deepseek-reasoner",
		},
		Timeout:        2 * time.Minute,
		MaxRetries:     10,
		RetryBaseDelay: 500 * time.Millisecond,
		RetryMaxDelay:  32 * time.Second,
	}
}
