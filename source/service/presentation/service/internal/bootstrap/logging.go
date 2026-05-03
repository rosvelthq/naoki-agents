package bootstrap

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	pglog "naokiagents/service/adapters/logging/postgres"
	slogadapter "naokiagents/service/adapters/logging/slog"
	logging "naokiagents/service/core/application/services/logging"
	"naokiagents/service/core/ports/output"
)

func consoleSlog(w io.Writer) *slog.Logger {
	return slog.New(slogadapter.NewColoredTextHandler(w, nil))
}

// BuildLogger returns [output.Logger] from NAOKI_LOG_SINK (comma-separated).
// stdout/stderr: [INF] time then one line TGS… MSG… CTX… when message is Entry JSON. postgres|pg: table rows.
// cloudwatch: not wired — warns and returns [output.Discard]. Unknown tokens skipped.
// Empty / no recognized sinks: [output.Discard].
func BuildLogger(cfg Config, db *sql.DB) output.Logger {
	var loggers []output.Logger
	for _, sink := range splitLogSinks(cfg.LogSink) {
		switch sink {
		case "stdout":
			loggers = append(loggers, slogadapter.New(consoleSlog(os.Stdout)))
		case "stderr":
			loggers = append(loggers, slogadapter.New(consoleSlog(os.Stderr)))
		case "postgres", "pg":
			if db == nil {
				fmt.Fprintln(os.Stderr, "bootstrap: NAOKI_LOG_SINK=postgres requires a database pool, falling back to discard logger")
				return output.Discard
			}
			loggers = append(loggers, pglog.New(db, pglog.Options{
				Table:     cfg.LogPgTable,
				LogGroup:  cfg.LogPgGroup,
				LogStream: cfg.LogPgStream,
			}))
		case "cloudwatch":
			fmt.Fprintln(os.Stderr, "bootstrap: NAOKI_LOG_SINK=cloudwatch not wired, falling back to discard logger")
			return output.Discard
		default:
			continue
		}
	}
	if len(loggers) == 0 {
		return output.Discard
	}
	g := logging.BuildLoggersGroup(loggers...)
	return &g
}

func splitLogSinks(raw string) []string {
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		s := strings.ToLower(strings.TrimSpace(p))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
