package log

type Level string

const (
	LevelInfo  Level = "INFO"
	LevelDebug Level = "DEBUG"
	LevelWarn  Level = "WARN"
	LevelError Level = "ERROR"
)

type Severity string

const (
	SeverityTrace    Severity = "TRACE"
	SeverityNotice   Severity = "NOTICE"
	SeverityCritical Severity = "CRITICAL"
	SeverityFatal    Severity = "FATAL"
)
