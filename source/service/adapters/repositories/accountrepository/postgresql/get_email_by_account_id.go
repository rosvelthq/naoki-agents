package postgresql

import (
	"context"
	"fmt"
	"strings"
)

func (r *Repository) GetEmailsByAccountIDs(ctx context.Context, accountIDs []string) (map[string]string, error) {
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
		`SELECT ia.id, au.email
		 FROM idn_accounts ia
		 JOIN auth.users au ON au.id = ia.rid
		 WHERE ia.id IN (%s) AND COALESCE(au.email, '') <> ''`,
		strings.Join(placeholders, ","),
	)

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get emails by account ids: %w", err)
	}
	defer rows.Close()

	out := make(map[string]string, len(accountIDs))
	for rows.Next() {
		var id, email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, fmt.Errorf("scan email row: %w", err)
		}
		out[id] = email
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate email rows: %w", err)
	}
	return out, nil
}
