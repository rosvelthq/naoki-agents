package logging

import (
	"naokiagents/service/core/ports/output"
)

type GroupBuilder struct {
	loggers []output.Logger
}

func (a *GroupBuilder) Add(loggers ...output.Logger) *GroupBuilder {
	if a.loggers == nil {
		a.loggers = make([]output.Logger, 0)
	}

	for _, logger := range loggers {
		switch logger := logger.(type) {
		case nil:
			// Skip nil loggers
		case *LoggersGroup:
			a.loggers = append(a.loggers, flattenLoggers(logger.loggers)...)
		default:
			a.loggers = append(a.loggers, logger)
		}
	}

	return a
}

func (b *GroupBuilder) Build() LoggersGroup {
	return LoggersGroup{loggers: b.loggers}
}

func BuildLoggersGroup(loggers ...output.Logger) LoggersGroup {
	builder := GroupBuilder{
		loggers: make([]output.Logger, 0),
	}

	builder.Add(loggers...)
	return builder.Build()
}

func flattenLoggers(loggers []output.Logger) []output.Logger {
	var result []output.Logger
	for _, logger := range loggers {
		switch logger := logger.(type) {
		case nil:
			// Skip nil loggers
		case *LoggersGroup:
			result = append(result, flattenLoggers(logger.loggers)...)
		default:
			result = append(result, logger)
		}
	}
	return result
}
