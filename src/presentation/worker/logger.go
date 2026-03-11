package main

import (
	"log/slog"
	"os"
	"strings"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

var _ ports.Logger = (*SlogLogger)(nil)

// SlogLogger implements ports.Logger using the standard library slog package.
type SlogLogger struct {
	logger *slog.Logger
}

// NewLogger creates a new structured logger from config.
func NewLogger(cfg LoggingConfig) *SlogLogger {
	level := parseLevel(cfg.Level)
	opts := &slog.HandlerOptions{Level: level}

	var handler slog.Handler
	switch strings.ToLower(cfg.Format) {
	case "text":
		handler = slog.NewTextHandler(os.Stdout, opts)
	default:
		handler = slog.NewJSONHandler(os.Stdout, opts)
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

func (l *SlogLogger) WithJob(jobID string) ports.Logger {
	return &SlogLogger{logger: l.logger.With("job_id", jobID)}
}

func (l *SlogLogger) WithPhase(phase job.Phase) ports.Logger {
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
