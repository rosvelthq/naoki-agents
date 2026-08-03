// Package database opens the service's Postgres handle with the pgx settings
// the deployment topology requires.
package database

import (
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Open returns a *sql.DB via pgx configured for Supabase's transaction-mode
// pooler (:6543), where consecutive queries may land on different server
// connections.
func Open(dsn string) (*sql.DB, error) {
	cfg, err := connConfig(dsn)
	if err != nil {
		return nil, err
	}
	return stdlib.OpenDB(*cfg), nil
}

func connConfig(dsn string) (*pgx.ConnConfig, error) {
	if dsn == "" {
		return nil, fmt.Errorf("database url is empty")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	// CacheDescribe keeps parameter/result types on the client and re-sends
	// SQL on every execution, so nothing has to survive server-side between
	// round trips. The pgx default (CacheStatement) leaves named prepared
	// statements the pooler cannot resolve; SimpleProtocol and Exec lose the
	// column types and encode []byte JSON payloads as bytea (SQLSTATE 22P02).
	cfg.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	return cfg, nil
}
