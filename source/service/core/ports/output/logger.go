package output

import domainlog "naokiagents/service/core/domain/log"

// Logger is the structured logging port.
type Logger interface {
	With(modifier func(log domainlog.Unknown) domainlog.Unknown) Logger
	Log(log domainlog.Writable)
}

type discardLogger struct{}

func (discardLogger) With(func(domainlog.Unknown) domainlog.Unknown) Logger { return discardLogger{} }
func (discardLogger) Log(domainlog.Writable)                                {}

// Discard is a no-op Logger. Use as a default when no sink is configured.
var Discard Logger = discardLogger{}
