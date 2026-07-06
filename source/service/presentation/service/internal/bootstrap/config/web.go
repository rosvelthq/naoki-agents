package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type WebConfig struct {
	TavilyAPIKey string
}

func loadWeb() WebConfig {
	return WebConfig{
		TavilyAPIKey: env.GetString("INTERNAL:TAVILY:API_KEY").Default(""),
	}
}
