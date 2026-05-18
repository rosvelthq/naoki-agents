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
		Sink: env.GetString("NAOKI_LOG_SINK").Default(""),
		PG:   loadLoggingPG(),
		CW:   loadLoggingCW(),
	}
}

func loadLoggingPG() LoggingPGConfig {
	return LoggingPGConfig{
		Table:  env.GetString("NAOKI_LOGGING_PG_TABLE").Default("__logs"),
		Group:  env.GetString("NAOKI_LOGGING_PG_GROUP").Default(""),
		Stream: env.GetString("NAOKI_LOGGING_PG_STREAM").Default(""),
	}
}

func loadLoggingCW() LoggingCWConfig {
	return LoggingCWConfig{
		Group:  env.GetString("NAOKI_LOGGING_CW_GROUP").Default(""),
		Stream: env.GetString("NAOKI_LOGGING_CW_STREAM").Default(""),
	}
}
