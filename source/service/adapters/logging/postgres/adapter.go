// Package postgres implements [output.Logger] by inserting structured rows into
// a Postgres table (__logs by default). Schema is ensured in-process (CREATE IF
// NOT EXISTS) — no Supabase migration files.
//
// Existing deployments that already created an older __logs shape need a manual
// migration (ALTER DROP columns / backfill message) or DROP TABLE before this DDL applies.
package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// DefaultTable is the default log table name (double-underscore prefix).
const DefaultTable = "__logs"

var safeIdent = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Options configures the adapter. Zero Table uses [DefaultTable].
type Options struct {
	Table    string
	LogGroup string
	// LogStream is a secondary partition key (CloudWatch-style stream, e.g. env or host).
	LogStream string
}

type schemaGuard struct {
	once sync.Once
}

// Adapter wires [output.Logger] to a Postgres table.
type Adapter struct {
	db        *sql.DB
	table     string
	logGroup  string
	logStream string
	mods      []func(domainlog.Unknown) domainlog.Unknown
	schema    *schemaGuard
}

var _ output.Logger = (*Adapter)(nil)

// New returns an adapter that uses db. Table / group / stream are normalised;
// invalid table identifiers fall back to [DefaultTable].
func New(db *sql.DB, o Options) *Adapter {
	t := strings.TrimSpace(o.Table)
	if t == "" {
		t = DefaultTable
	}
	if !safeIdent.MatchString(t) {
		fmt.Fprintf(os.Stderr, "logging/postgres: invalid table name %q, using %s\n", t, DefaultTable)
		t = DefaultTable
	}
	g := strings.TrimSpace(o.LogGroup)
	if g == "" {
		g = "naoki/service"
	}
	s := strings.TrimSpace(o.LogStream)
	if s == "" {
		s = "dev"
	}
	return &Adapter{db: db, table: t, logGroup: g, logStream: s, schema: &schemaGuard{}}
}

func quoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func (a *Adapter) ensureSchema() {
	a.schema.once.Do(func() {
		if a.db == nil {
			return
		}
		tq := quoteIdent(a.table)
		idxName := quoteIdent(a.table + "_i_group_stream_time")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// log_stream: optional partition for queries (e.g. NAOKI_LOGGING_PG_STREAM); not duplicated in message JSON.
		ddl := fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS %s (
	id bigserial PRIMARY KEY,
	log_group text NOT NULL,
	log_stream text NOT NULL,
	recorded_at timestamptz NOT NULL DEFAULT now(),
	level text NOT NULL,
	message text NOT NULL
)`, tq)
		if _, err := a.db.ExecContext(ctx, ddl); err != nil {
			fmt.Fprintf(os.Stderr, "logging/postgres: ensure schema (table): %v (table=%s)\n", err, a.table)
			return
		}
		idx := fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s ON %s (log_group, log_stream, recorded_at DESC)`, idxName, tq)
		if _, err := a.db.ExecContext(ctx, idx); err != nil {
			fmt.Fprintf(os.Stderr, "logging/postgres: ensure schema (index): %v (table=%s)\n", err, a.table)
		}
	})
}

// With returns a child logger with the modifier appended to the pile.
func (a *Adapter) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	child := &Adapter{
		db:        a.db,
		table:     a.table,
		logGroup:  a.logGroup,
		logStream: a.logStream,
		schema:    a.schema,
	}
	child.mods = append(append([]func(domainlog.Unknown) domainlog.Unknown{}, a.mods...), mod)
	return child
}

func (a *Adapter) Log(wl domainlog.Writable) {
	if a.db == nil {
		return
	}
	a.ensureSchema()
	entry := domainlog.Snapshot(domainlog.Apply(wl, a.mods))
	a.emit(&entry)
}

func (a *Adapter) emit(entry *domainlog.Entry) {
	now := time.Now().UTC()
	payload, err := json.Marshal(entry)
	if err != nil {
		return
	}

	tq := quoteIdent(a.table)
	q := fmt.Sprintf(`
INSERT INTO %s (log_group, log_stream, recorded_at, level, message)
VALUES ($1, $2, $3::timestamptz, $4, $5)`, tq)

	go func() {
		insertCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = a.db.ExecContext(insertCtx, q,
			a.logGroup, a.logStream, now, string(entry.Level()), string(payload))
	}()
}
