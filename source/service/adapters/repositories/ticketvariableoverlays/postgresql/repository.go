// Package postgresql is the [output.TicketVariableOverlayRepository] adapter.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketVariableOverlayRepository = (*Repository)(nil)

type Repository struct {
	pg    *postgresql.Client
	org   input.CurrentOrganization
	Key   string
	KeyID string
}

func ValidateKeyConfig(key, keyID string) error {
	if key == "" {
		return errors.New("encryption key is required")
	}
	if keyID == "" {
		return errors.New("key id is required")
	}
	return nil
}

func New(pg *postgresql.Client, org input.CurrentOrganization, key, keyID string) (*Repository, error) {
	return &Repository{pg: pg, org: org, Key: key, KeyID: keyID}, nil
}

func (r *Repository) ListByTicket(ctx context.Context, ticketID string) ([]variable.Overlay, error) {
	if ticketID == "" {
		return nil, errors.New("ticket_id is required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_id, repository_id, name, value_target, sensitive,
		        value, reference, key_id, created_at, updated_at
		 FROM wsp_ticket_variable_overlays
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY repository_id, name, value_target`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return nil, fmt.Errorf("query ticket variable overlays: %w", err)
	}
	defer rows.Close()

	var out []variable.Overlay
	for rows.Next() {
		var (
			o         variable.Overlay
			target    string
			value     sql.NullString
			reference sql.NullString
			keyID     sql.NullString
		)
		if err := rows.Scan(
			&o.ID, &o.OrganizationID, &o.TicketID, &o.RepositoryID, &o.Name, &target, &o.Sensitive,
			&value, &reference, &keyID, &o.CreatedAt, &o.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ticket variable overlays: %w", err)
		}
		o.ValueTarget = variable.ValueTarget(target)
		if o.Sensitive {
			o.Value = ""
			if reference.Valid {
				o.Reference = reference.String
			}
			if keyID.Valid {
				o.KeyID = keyID.String
			}
		} else if value.Valid {
			o.Value = value.String
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *Repository) Upsert(ctx context.Context, o variable.Overlay) error {
	if o.TicketID == "" || o.RepositoryID == "" || o.Name == "" || o.ValueTarget == "" {
		return errors.New("ticket_id, repository_id, name, and value_target are required")
	}
	cleartext := o.Value
	if cleartext == "" {
		return errors.New("overlay value is required")
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert overlay tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingSensitive sql.NullBool
	lockErr := tx.QueryRowContext(ctx,
		`SELECT sensitive FROM wsp_ticket_variable_overlays
		 WHERE organization_id = $1 AND ticket_id = $2 AND repository_id = $3
		   AND name = $4 AND value_target = $5
		 FOR UPDATE`,
		r.org.ID(), o.TicketID, o.RepositoryID, o.Name, string(o.ValueTarget),
	).Scan(&existingSensitive)
	if lockErr != nil && !errors.Is(lockErr, sql.ErrNoRows) {
		return fmt.Errorf("lock overlay: %w", lockErr)
	}
	if lockErr == nil && existingSensitive.Bool && !o.Sensitive {
		return variable.ErrSensitiveOneWay
	}

	if o.Sensitive {
		if err := ValidateKeyConfig(r.Key, r.KeyID); err != nil {
			return err
		}
		ref := o.Reference
		if ref == "" {
			ref = fmt.Sprintf("secret://naoki/overlay/%s/%s/%s/%s", o.TicketID, o.RepositoryID, o.Name, o.ValueTarget)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO wsp_ticket_variable_overlays (
				organization_id, ticket_id, repository_id, name, value_target, sensitive,
				value, reference, ciphertext, key_id, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, true,
				NULL, $6, pgp_sym_encrypt($7, $8), $9, now(), now()
			)
			ON CONFLICT (organization_id, ticket_id, repository_id, name, value_target) DO UPDATE SET
				sensitive  = true,
				value      = NULL,
				reference  = EXCLUDED.reference,
				ciphertext = EXCLUDED.ciphertext,
				key_id     = EXCLUDED.key_id,
				updated_at = now()`,
			r.org.ID(), o.TicketID, o.RepositoryID, o.Name, string(o.ValueTarget),
			ref, cleartext, r.Key, r.KeyID,
		); err != nil {
			return fmt.Errorf("upsert ticket variable overlay: %w", err)
		}
	} else {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO wsp_ticket_variable_overlays (
				organization_id, ticket_id, repository_id, name, value_target, sensitive,
				value, reference, ciphertext, key_id, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5, false,
				$6, NULL, NULL, NULL, now(), now()
			)
			ON CONFLICT (organization_id, ticket_id, repository_id, name, value_target) DO UPDATE SET
				sensitive  = false,
				value      = EXCLUDED.value,
				reference  = NULL,
				ciphertext = NULL,
				key_id     = NULL,
				updated_at = now()
			WHERE wsp_ticket_variable_overlays.sensitive = false`,
			r.org.ID(), o.TicketID, o.RepositoryID, o.Name, string(o.ValueTarget), cleartext,
		)
		if err != nil {
			return fmt.Errorf("upsert ticket variable overlay: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return variable.ErrSensitiveOneWay
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert overlay: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error {
	if ticketID == "" || repositoryID == "" || name == "" || target == "" {
		return errors.New("ticket_id, repository_id, name, and value_target are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_ticket_variable_overlays
		 WHERE organization_id = $1 AND ticket_id = $2 AND repository_id = $3
		   AND name = $4 AND value_target = $5`,
		r.org.ID(), ticketID, repositoryID, name, string(target),
	)
	if err != nil {
		return fmt.Errorf("delete ticket variable overlay: %w", err)
	}
	return nil
}

func (r *Repository) DeleteByTicket(ctx context.Context, ticketID string) error {
	if ticketID == "" {
		return errors.New("ticket_id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_ticket_variable_overlays
		 WHERE organization_id = $1 AND ticket_id = $2`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return fmt.Errorf("delete ticket variable overlays by ticket: %w", err)
	}
	return nil
}
