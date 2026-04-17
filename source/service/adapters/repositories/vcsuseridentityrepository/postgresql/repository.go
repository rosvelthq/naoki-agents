package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VCSUserIdentityRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// Upsert inserts or refreshes the identity keyed by (account_id, provider).
// Access token and scopes are always overwritten by the fresh exchange —
// there is no token rotation on this path yet (plan 07 keeps scopes minimal).
func (r *Repository) Upsert(ctx context.Context, ident vcs.UserIdentity) (string, error) {
	if ident.AccountID == "" || ident.Provider == "" || ident.AccessToken == "" {
		return "", errors.New("account_id, provider and access_token are required")
	}
	var expires sql.NullTime
	if ident.TokenExpiresAt != nil {
		expires = sql.NullTime{Time: *ident.TokenExpiresAt, Valid: true}
	}
	scopes := strings.Join(ident.Scopes, ",")

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_user_identities
		    (account_id, provider, provider_user_id, login, access_token, scopes, token_expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		 ON CONFLICT (account_id, provider) DO UPDATE SET
		    provider_user_id = EXCLUDED.provider_user_id,
		    login            = EXCLUDED.login,
		    access_token     = EXCLUDED.access_token,
		    scopes           = EXCLUDED.scopes,
		    token_expires_at = EXCLUDED.token_expires_at,
		    updated_at       = now()
		 RETURNING id`,
		ident.AccountID, string(ident.Provider), ident.ProviderUserID, ident.Login,
		ident.AccessToken, scopes, expires,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert vcs user identity: %w", err)
	}
	return id, nil
}

func (r *Repository) GetByAccount(ctx context.Context, accountID string, provider vcs.ProviderKind) (*vcs.UserIdentity, error) {
	var (
		ident      vcs.UserIdentity
		prov       string
		scopes     string
		expires    sql.NullTime
		createdAt  time.Time
		updatedAt  time.Time
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, account_id, provider, provider_user_id, login, access_token, scopes, token_expires_at, created_at, updated_at
		 FROM vcs_user_identities WHERE account_id = $1 AND provider = $2`,
		accountID, string(provider),
	).Scan(
		&ident.ID, &ident.AccountID, &prov, &ident.ProviderUserID, &ident.Login,
		&ident.AccessToken, &scopes, &expires, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get vcs user identity: %w", err)
	}
	ident.Provider = vcs.ProviderKind(prov)
	ident.CreatedAt = createdAt
	ident.UpdatedAt = updatedAt
	if expires.Valid {
		t := expires.Time
		ident.TokenExpiresAt = &t
	}
	if scopes != "" {
		ident.Scopes = strings.Split(scopes, ",")
	}
	return &ident, nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_user_identities WHERE id = $1`, id,
	)
	if err != nil {
		return fmt.Errorf("delete vcs user identity: %w", err)
	}
	return nil
}
