package database

import (
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestConnConfig_setsPoolerSafeExecMode(t *testing.T) {
	t.Parallel()

	cases := []string{
		"postgresql://u:p@host:6543/postgres",
		"postgresql://u:p@host:6543/postgres?sslmode=require",
		"postgresql://u:p@host:6543/postgres?default_query_exec_mode=cache_statement",
		"postgresql://u:p@host:6543/postgres?default_query_exec_mode=simple_protocol",
		"postgresql://postgres:postgres@127.0.0.1:11022/postgres",
	}
	for _, dsn := range cases {
		cfg, err := connConfig(dsn)
		if err != nil {
			t.Fatalf("connConfig(%q): %v", dsn, err)
		}
		if cfg.DefaultQueryExecMode != pgx.QueryExecModeCacheDescribe {
			t.Fatalf("dsn %q: mode = %v, want CacheDescribe", dsn, cfg.DefaultQueryExecMode)
		}
		if cfg.DescriptionCacheCapacity <= 0 {
			t.Fatalf("dsn %q: description cache disabled", dsn)
		}
	}
}

func TestConnConfig_empty(t *testing.T) {
	t.Parallel()
	if _, err := connConfig(""); err == nil {
		t.Fatal("expected error for empty dsn")
	}
}

func TestConnConfig_invalid(t *testing.T) {
	t.Parallel()
	if _, err := connConfig("://bad"); err == nil {
		t.Fatal("expected error for invalid dsn")
	}
}
