// Package wiring is the seeder's DI root. Only three things are wired: a
// database handle, a minimal Supabase auth client (for Signup/Login), and
// the seed-specific env vars. No HTTP server, no workers, no use cases.
package wiring

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/supabaseauth"
)

// Config mirrors the subset of presentation env vars the seeder needs.
type Config struct {
	DatabaseURL    string
	SupabaseURL    string
	PublishableKey string
}

// Deps is what seeders receive. The DB is shared across sets so a single
// run can span multiple sets in the future; callers wrap their own writes
// in transactions if they need atomicity.
type Deps struct {
	Config Config
	DB     *sql.DB
	Auth   *supabaseauth.Client
}

// Close releases the DB handle. The auth client holds no state.
func (d *Deps) Close() error {
	if d == nil || d.DB == nil {
		return nil
	}
	return d.DB.Close()
}

// ConfigFromEnv reads the ambient shell environment. Missing required values
// surface as errors at Build() time, not here, so tests can construct partial
// configs.
func ConfigFromEnv(env map[string]string) Config {
	return Config{
		DatabaseURL:    env["INTERNAL__DATABASE_URLS__PRIMARY"],
		SupabaseURL:    env["EXTERNALS__SUPABASE__URL"],
		PublishableKey: env["EXTERNALS__SUPABASE__PUBLISHABLE_KEY"],
	}
}

// Build opens the DB and the Supabase HTTP client. The caller must call
// Deps.Close when done.
func Build(ctx context.Context, cfg Config) (*Deps, error) {
	if cfg.DatabaseURL == "" {
		return nil, errors.New("INTERNAL__DATABASE_URLS__PRIMARY is required")
	}
	if cfg.SupabaseURL == "" || cfg.PublishableKey == "" {
		return nil, errors.New("EXTERNALS__SUPABASE__URL and EXTERNALS__SUPABASE__PUBLISHABLE_KEY are required")
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	auth, err := supabaseauth.New(supabaseauth.Config{
		BaseURL: cfg.SupabaseURL,
		APIKey:  cfg.PublishableKey,
	})
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init supabase client: %w", err)
	}

	return &Deps{Config: cfg, DB: db, Auth: auth}, nil
}
