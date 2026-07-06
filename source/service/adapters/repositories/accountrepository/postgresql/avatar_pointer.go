package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"naokiagents/service/core/ports/output"
)

var _ output.AccountAvatarPointer = (*Repository)(nil)

func (r *Repository) GetAccountAvatarObjectID(ctx context.Context, accountID string) (string, error) {
	var objectID sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT avatar_object_id FROM idn_accounts WHERE id = $1`, accountID,
	).Scan(&objectID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("query account avatar pointer: %w", err)
	}
	return objectID.String, nil
}

func (r *Repository) GetAccountAvatarObjectIDs(ctx context.Context, accountIDs []string) (map[string]string, error) {
	if len(accountIDs) == 0 {
		return map[string]string{}, nil
	}

	args := make([]any, len(accountIDs))
	placeholders := make([]string, len(accountIDs))
	for i, id := range accountIDs {
		args[i] = id
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	query := fmt.Sprintf(
		`SELECT id, avatar_object_id FROM idn_accounts
		 WHERE id IN (%s) AND COALESCE(avatar_object_id, '') <> ''`,
		strings.Join(placeholders, ","),
	)

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query account avatar pointers: %w", err)
	}
	defer rows.Close()

	out := make(map[string]string, len(accountIDs))
	for rows.Next() {
		var id, objectID string
		if err := rows.Scan(&id, &objectID); err != nil {
			return nil, fmt.Errorf("scan account avatar pointer row: %w", err)
		}
		out[id] = objectID
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate account avatar pointer rows: %w", err)
	}
	return out, nil
}

func (r *Repository) SetAccountAvatarObjectID(ctx context.Context, accountID string, objectID *string) error {
	if _, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE idn_accounts SET avatar_object_id = $2, updated_at = now() WHERE id = $1`,
		accountID, objectID,
	); err != nil {
		return fmt.Errorf("set account avatar pointer: %w", err)
	}
	return nil
}
