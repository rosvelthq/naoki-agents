package logging

import "naokiagents/service/core/ports/output"
import "naokiagents/service/core/domain/log"

type LoggersGroup struct {
	modifiers []func(log log.Unknown) log.Unknown
	loggers   []output.Logger
}

var _ output.Logger = (*LoggersGroup)(nil)

func (lg *LoggersGroup) Log(writableLog log.Writable) {
	if len(lg.loggers) == 0 || writableLog == nil {
		return
	}
	writableLog = log.Apply(writableLog, lg.modifiers)
	for _, logger := range lg.loggers {
		logger.Log(writableLog)
	}
}

func (lg *LoggersGroup) With(modifier func(log log.Unknown) log.Unknown) output.Logger {
	if lg.modifiers == nil {
		lg.modifiers = make([]func(log log.Unknown) log.Unknown, 0)
	}

	lg.modifiers = append(lg.modifiers, modifier)
	return lg
}
