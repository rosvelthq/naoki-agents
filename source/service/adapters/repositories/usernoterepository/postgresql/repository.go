package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.UserMemoryRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) List(ctx context.Context, accountID string) ([]memory.UserNote, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, account_id, key, body, origin, created_at, updated_at
		 FROM mem_usr_memories WHERE account_id = $1
		 ORDER BY (key IS NULL), created_at, id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("list user notes: %w", err)
	}
	defer rows.Close()
	var out []memory.UserNote
	for rows.Next() {
		var n memory.UserNote
		var key sql.NullString
		var origin string
		if err := rows.Scan(&n.ID, &n.AccountID, &key, &n.Body, &origin, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan user note: %w", err)
		}
		n.Key, n.Origin = memory.ProfileKey(key.String), memory.UserNoteOrigin(origin)
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repository) UpsertProfile(ctx context.Context, accountID string, key memory.ProfileKey, value string, by memory.UserNoteOrigin) error {
	n := memory.UserNote{AccountID: accountID, Key: key, Body: value, Origin: by}
	if key == "" {
		return fmt.Errorf("%w: profile key is required", memory.ErrInvalid)
	}
	if err := n.Validate(); err != nil {
		return err
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO mem_usr_memories (account_id, key, body, origin) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (account_id, key) WHERE key IS NOT NULL DO UPDATE SET
			body = EXCLUDED.body, origin = EXCLUDED.origin, updated_at = now()`,
		accountID, string(key), value, string(by))
	if err != nil {
		return fmt.Errorf("upsert user profile: %w", err)
	}
	return nil
}

func (r *Repository) DeleteProfile(ctx context.Context, accountID string, key memory.ProfileKey) error {
	if accountID == "" || key == "" {
		return fmt.Errorf("%w: account and profile key are required", memory.ErrInvalid)
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM mem_usr_memories WHERE account_id = $1 AND key = $2`, accountID, string(key))
	if err != nil {
		return fmt.Errorf("delete user profile: %w", err)
	}
	return nil
}

func (r *Repository) AddNote(ctx context.Context, accountID, body string, by memory.UserNoteOrigin) (string, error) {
	n := memory.UserNote{AccountID: accountID, Body: body, Origin: by}
	if err := n.Validate(); err != nil {
		return "", err
	}
	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO mem_usr_memories (account_id, body, origin)
		 SELECT $1::uuid, $2, $3
		 WHERE (SELECT count(*) FROM mem_usr_memories WHERE account_id = $1::uuid AND key IS NULL) < $4
		 RETURNING id`,
		accountID, body, string(by), memory.FreeUserNotesMax).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", memory.ErrLimitReached
	}
	if err != nil {
		return "", fmt.Errorf("insert user note: %w", err)
	}
	return id, nil
}

func (r *Repository) DeleteNote(ctx context.Context, accountID, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM mem_usr_memories WHERE account_id = $1 AND id = $2`, accountID, id)
	if err != nil {
		return fmt.Errorf("delete user note: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return memory.ErrNoteNotFound
	}
	return nil
}
