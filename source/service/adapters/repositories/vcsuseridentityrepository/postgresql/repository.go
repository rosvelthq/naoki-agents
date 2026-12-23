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

// errNoKey refuses to store or read tokens without the vault key rather than
// fall back to plaintext.
var errNoKey = errors.New("vcs user identity: INTERNAL__SECRETS__PROJECT__KEY is not configured")

type Repository struct {
	pg *postgresql.Client
	// key is the pgp_sym_encrypt symmetric key for access tokens (the same
	// INTERNAL__SECRETS__PROJECT__KEY that guards the project vault).
	key string
}

func NewRepository(pg *postgresql.Client, key string) *Repository {
	return &Repository{pg: pg, key: key}
}

// Upsert inserts or refreshes the identity keyed by (account_id, provider).
// Access token and scopes are always overwritten by the fresh exchange —
// there is no token rotation on this path yet (plan 07 keeps scopes minimal).
func (r *Repository) Upsert(ctx context.Context, ident vcs.UserIdentity) (string, error) {
	if ident.AccountID == "" || ident.Provider == "" || ident.AccessToken == "" {
		return "", errors.New("account_id, provider and access_token are required")
	}
	if r.key == "" {
		return "", errNoKey
	}
	var expires, refreshExpires sql.NullTime
	if ident.TokenExpiresAt != nil {
		expires = sql.NullTime{Time: *ident.TokenExpiresAt, Valid: true}
	}
	if ident.RefreshTokenExpiresAt != nil {
		refreshExpires = sql.NullTime{Time: *ident.RefreshTokenExpiresAt, Valid: true}
	}
	scopes := strings.Join(ident.Scopes, ",")

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_identities
		    (account_id, provider, account_rid, login, access_token_cipher, scopes, token_expires_at,
		     refresh_token_cipher, refresh_token_expires_at, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, pgp_sym_encrypt($5, $8), $6, $7,
		         CASE WHEN $9 = '' THEN NULL ELSE pgp_sym_encrypt($9, $8) END, $10, now(), now())
		 ON CONFLICT (account_id, provider) DO UPDATE SET
		    account_rid      = EXCLUDED.account_rid,
		    login            = EXCLUDED.login,
		    access_token     = NULL,
		    access_token_cipher = EXCLUDED.access_token_cipher,
		    scopes           = EXCLUDED.scopes,
		    token_expires_at = EXCLUDED.token_expires_at,
		    refresh_token_cipher     = EXCLUDED.refresh_token_cipher,
		    refresh_token_expires_at = EXCLUDED.refresh_token_expires_at,
		    updated_at       = now()
		 RETURNING id`,
		ident.AccountID, string(ident.Provider), ident.AccountRID, ident.Login,
		ident.AccessToken, scopes, expires, r.key, ident.RefreshToken, refreshExpires,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert vcs user identity: %w", err)
	}
	return id, nil
}

func (r *Repository) GetByAccount(ctx context.Context, accountID string, provider vcs.ProviderKind) (*vcs.UserIdentity, error) {
	if r.key == "" {
		return nil, errNoKey
	}
	var (
		ident          vcs.UserIdentity
		prov           string
		scopes         string
		expires        sql.NullTime
		refreshToken   sql.NullString
		refreshExpires sql.NullTime
		createdAt      time.Time
		updatedAt      time.Time
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, account_id, provider, account_rid, login,
		        COALESCE(pgp_sym_decrypt(access_token_cipher, $3), access_token),
		        scopes, token_expires_at,
		        pgp_sym_decrypt(refresh_token_cipher, $3), refresh_token_expires_at,
		        created_at, updated_at
		 FROM vcs_identities WHERE account_id = $1 AND provider = $2`,
		accountID, string(provider), r.key,
	).Scan(
		&ident.ID, &ident.AccountID, &prov, &ident.AccountRID, &ident.Login,
		&ident.AccessToken, &scopes, &expires, &refreshToken, &refreshExpires, &createdAt, &updatedAt,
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
	ident.RefreshToken = refreshToken.String
	if refreshExpires.Valid {
		t := refreshExpires.Time
		ident.RefreshTokenExpiresAt = &t
	}
	return &ident, nil
}

// EncryptPlaintextTokens moves tokens written before encryption into
// ciphertext. Idempotent; returns how many rows it rewrote.
func (r *Repository) EncryptPlaintextTokens(ctx context.Context) (int64, error) {
	if r.key == "" {
		return 0, errNoKey
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE vcs_identities
		 SET access_token_cipher = pgp_sym_encrypt(access_token, $1), access_token = NULL
		 WHERE access_token IS NOT NULL`, r.key,
	)
	if err != nil {
		return 0, fmt.Errorf("encrypt plaintext vcs tokens: %w", err)
	}
	return res.RowsAffected()
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM vcs_identities WHERE id = $1`, id,
	)
	if err != nil {
		return fmt.Errorf("delete vcs user identity: %w", err)
	}
	return nil
}
