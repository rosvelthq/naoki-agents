package main

import (
	"log/slog"
	"os"
	"strings"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.Logger = (*SlogLogger)(nil)

// SlogLogger implements output.Logger using the standard library slog package.
type SlogLogger struct {
	logger *slog.Logger
}

// NewLogger creates a new structured logger.
func NewLogger(level, format string) *SlogLogger {
	lvl := parseLevel(level)
	opts := &slog.HandlerOptions{Level: lvl}

	var handler slog.Handler
	switch strings.ToLower(format) {
	case "json":
		handler = slog.NewJSONHandler(os.Stdout, opts)
	default:
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	return &SlogLogger{logger: slog.New(handler)}
}

func (l *SlogLogger) Debug(msg string, fields ...ports.Field) {
	l.logger.Debug(msg, fieldsToAttrs(fields)...)
}

func (l *SlogLogger) Info(msg string, fields ...ports.Field) {
	l.logger.Info(msg, fieldsToAttrs(fields)...)
}

func (l *SlogLogger) Warn(msg string, fields ...ports.Field) {
	l.logger.Warn(msg, fieldsToAttrs(fields)...)
}

func (l *SlogLogger) Error(msg string, fields ...ports.Field) {
	l.logger.Error(msg, fieldsToAttrs(fields)...)
}

func (l *SlogLogger) WithJob(jobID string) output.Logger {
	return &SlogLogger{logger: l.logger.With("job_id", jobID)}
}

func (l *SlogLogger) WithPhase(phase job.Phase) output.Logger {
	return &SlogLogger{logger: l.logger.With("phase", string(phase))}
}

func fieldsToAttrs(fields []ports.Field) []any {
	attrs := make([]any, 0, len(fields)*2)
	for _, f := range fields {
		attrs = append(attrs, f.Key, f.Value)
	}
	return attrs
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
