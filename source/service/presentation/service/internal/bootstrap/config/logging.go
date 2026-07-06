package config

import "naokiagents/service/presentation/service/internal/bootstrap/env"

type LoggingConfig struct {
	Sink string
	PG   LoggingPGConfig
	CW   LoggingCWConfig
}

type LoggingPGConfig struct {
	Table  string
	Group  string
	Stream string
}

type LoggingCWConfig struct {
	Group  string
	Stream string
}

func loadLogging() LoggingConfig {
	return LoggingConfig{
		Sink: env.GetString("INTERNAL:LOGGING:SINK").Default(""),
		PG:   loadLoggingPG(),
		CW:   loadLoggingCW(),
	}
}

func loadLoggingPG() LoggingPGConfig {
	return LoggingPGConfig{
		Table:  env.GetString("INTERNAL:LOGGING:PG:TABLE").Default("__logs"),
		Group:  env.GetString("INTERNAL:LOGGING:PG:GROUP").Default(""),
		Stream: env.GetString("INTERNAL:LOGGING:PG:STREAM").Default(""),
	}
}

func loadLoggingCW() LoggingCWConfig {
	return LoggingCWConfig{
		Group:  env.GetString("INTERNAL:LOGGING:CW:GROUP").Default(""),
		Stream: env.GetString("INTERNAL:LOGGING:CW:STREAM").Default(""),
	}
}
