package demo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/scripts/service-seed/internal/supabaseauth"
	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedUser signs up user1@example.com (or logs in if already registered) and
// upserts the matching accounts row, returning the auth.users UUID.
//
// Supabase owns the UUID — our accounts.id must match, so the account row is
// not deterministic across fresh Supabase instances. Idempotency here means
// "same local DB + same Supabase yields the same account row", not "same UUID
// across two separate Supabase projects".
func seedUser(ctx context.Context, deps *wiring.Deps) (string, error) {
	user, err := deps.Auth.Signup(ctx, DemoEmail, DemoPassword)
	if err != nil {
		if !errors.Is(err, supabaseauth.ErrUserAlreadyRegistered) {
			return "", fmt.Errorf("signup: %w", err)
		}
		user, err = deps.Auth.Login(ctx, DemoEmail, DemoPassword)
		if err != nil {
			return "", fmt.Errorf("login existing user: %w", err)
		}
	}

	// accounts.id is a soft FK to auth.users (no DB-side constraint per the
	// initial schema). Upsert to cover the case where a previous seed run
	// created the Supabase user but crashed before inserting the accounts row.
	_, err = deps.DB.ExecContext(ctx,
		`INSERT INTO idn_accounts (id, rid, name, created_at, updated_at)
		 VALUES ($1, $1, $2, now(), now())
		 ON CONFLICT (id) DO NOTHING`,
		user.ID, DemoEmail,
	)
	if err != nil {
		return "", fmt.Errorf("insert account: %w", err)
	}

	// Defensive: the row must exist now. Catches the (impossible) case where
	// ON CONFLICT hid a constraint error on a different unique index.
	var exists bool
	if err := deps.DB.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM idn_accounts WHERE id = $1)`, user.ID,
	).Scan(&exists); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("verify account: %w", err)
	}
	if !exists {
		return "", errors.New("account row missing after insert")
	}
	return user.ID, nil
}
