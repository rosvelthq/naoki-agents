package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

// WebConfig holds web tool provider settings (execution loop).
type WebConfig struct {
	TavilyAPIKey string
}

func loadWeb() WebConfig {
	return WebConfig{
		TavilyAPIKey: env.GetString("NAOKI_TAVILY_API_KEY").Default(""),
	}
}
