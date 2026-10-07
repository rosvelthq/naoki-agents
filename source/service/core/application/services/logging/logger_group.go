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

// With returns a child group that applies modifier after the parent's. The
// receiver is never modified: the root group is shared by every handler and
// worker, so mutating it would leak one job's fields into all other logs.
func (lg *LoggersGroup) With(modifier func(log log.Unknown) log.Unknown) output.Logger {
	modifiers := make([]func(log log.Unknown) log.Unknown, 0, len(lg.modifiers)+1)
	modifiers = append(modifiers, lg.modifiers...)
	return &LoggersGroup{
		modifiers: append(modifiers, modifier),
		loggers:   lg.loggers,
	}
}
