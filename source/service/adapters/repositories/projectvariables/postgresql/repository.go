// Package postgresql is the [output.VariableRepository] adapter backed by
// wsp_variables (one row per name × value_target) + ticket overlays on resolve.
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

var _ output.VariableRepository = (*Repository)(nil)

// Repository encrypts sensitive values via pgcrypto (same seam as the
// former projectsecretvault adapter).
type Repository struct {
	pg    *postgresql.Client
	org   input.CurrentOrganization
	Key   string
	KeyID string
}

// ValidateKeyConfig reports whether key/keyID form a usable vault config.
func ValidateKeyConfig(key, keyID string) error {
	if key == "" {
		return errors.New("encryption key is required")
	}
	if keyID == "" {
		return errors.New("key id is required")
	}
	return nil
}

// New constructs the repository. Empty key is allowed (plaintext-only);
// sensitive upsert/resolve still requires a configured key.
func New(pg *postgresql.Client, org input.CurrentOrganization, key, keyID string) (*Repository, error) {
	if key != "" {
		if err := ValidateKeyConfig(key, keyID); err != nil {
			return nil, err
		}
	}
	return &Repository{pg: pg, org: org, Key: key, KeyID: keyID}, nil
}

func (r *Repository) ListByRepo(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error) {
	if projectID == "" || repositoryID == "" {
		return nil, errors.New("project_id and repository_id are required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT v.id, v.organization_id, v.project_id, v.repository_id, v.name, v.value_target, v.sensitive,
		        v.value, v.reference, v.key_id, v.created_at, v.updated_at
		 FROM wsp_variables v
		 WHERE v.organization_id = $1 AND v.project_id = $2 AND v.repository_id = $3
		 ORDER BY v.name, v.value_target`,
		r.org.ID(), projectID, repositoryID,
	)
	if err != nil {
		return nil, fmt.Errorf("query wsp_variables: %w", err)
	}
	defer rows.Close()

	var out []variable.Variable
	for rows.Next() {
		v, err := scanVariable(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) GetByName(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error) {
	if projectID == "" || repositoryID == "" || name == "" || target == "" {
		return nil, errors.New("project_id, repository_id, name, and value_target are required")
	}
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, project_id, repository_id, name, value_target, sensitive,
		        value, reference, key_id, created_at, updated_at
		 FROM wsp_variables
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		   AND name = $4 AND value_target = $5`,
		r.org.ID(), projectID, repositoryID, name, string(target),
	)
	v, err := scanVariable(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query wsp_variables by name: %w", err)
	}
	return &v, nil
}

func (r *Repository) Upsert(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error {
	if v.ProjectID == "" || v.RepositoryID == "" || v.Name == "" {
		return errors.New("project_id, repository_id, and name are required")
	}
	if len(targets) == 0 {
		return errors.New("at least one value_target is required")
	}

	cleartext := v.Value
	if cleartext == "" {
		return errors.New("variable value is required")
	}
	if v.Sensitive && (r.Key == "" || r.KeyID == "") {
		return errors.New("sensitive variables require project secret key configuration")
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert variable tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, target := range targets {
		var existingSensitive sql.NullBool
		lockErr := tx.QueryRowContext(ctx,
			`SELECT sensitive FROM wsp_variables
			 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
			   AND name = $4 AND value_target = $5
			 FOR UPDATE`,
			r.org.ID(), v.ProjectID, v.RepositoryID, v.Name, string(target),
		).Scan(&existingSensitive)
		if lockErr != nil && !errors.Is(lockErr, sql.ErrNoRows) {
			return fmt.Errorf("lock wsp_variables: %w", lockErr)
		}
		if lockErr == nil && existingSensitive.Bool && !v.Sensitive {
			return variable.ErrSensitiveOneWay
		}

		if v.Sensitive {
			ref := v.Reference
			if ref == "" {
				ref = fmt.Sprintf("secret://naoki/%s/%s/%s/%s", v.ProjectID, v.RepositoryID, v.Name, target)
			}
			_, err = tx.ExecContext(ctx,
				`INSERT INTO wsp_variables (
					organization_id, project_id, repository_id, name, value_target, sensitive,
					value, reference, ciphertext, key_id, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5, true,
					NULL, $6, pgp_sym_encrypt($7, $8), $9, now(), now()
				)
				ON CONFLICT (organization_id, project_id, repository_id, name, value_target) DO UPDATE SET
					sensitive  = true,
					value      = NULL,
					reference  = EXCLUDED.reference,
					ciphertext = EXCLUDED.ciphertext,
					key_id     = EXCLUDED.key_id,
					updated_at = now()`,
				r.org.ID(), v.ProjectID, v.RepositoryID, v.Name, string(target),
				ref, cleartext, r.Key, r.KeyID,
			)
		} else {
			res, execErr := tx.ExecContext(ctx,
				`INSERT INTO wsp_variables (
					organization_id, project_id, repository_id, name, value_target, sensitive,
					value, reference, ciphertext, key_id, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5, false,
					$6, NULL, NULL, NULL, now(), now()
				)
				ON CONFLICT (organization_id, project_id, repository_id, name, value_target) DO UPDATE SET
					sensitive  = false,
					value      = EXCLUDED.value,
					reference  = NULL,
					ciphertext = NULL,
					key_id     = NULL,
					updated_at = now()
				WHERE wsp_variables.sensitive = false`,
				r.org.ID(), v.ProjectID, v.RepositoryID, v.Name, string(target), cleartext,
			)
			if execErr != nil {
				err = execErr
			} else if n, _ := res.RowsAffected(); n == 0 {
				return variable.ErrSensitiveOneWay
			}
		}
		if err != nil {
			return fmt.Errorf("upsert wsp_variables: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert variable: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error {
	if projectID == "" || repositoryID == "" || name == "" || target == "" {
		return errors.New("project_id, repository_id, name, and value_target are required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_variables
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		   AND name = $4 AND value_target = $5`,
		r.org.ID(), projectID, repositoryID, name, string(target),
	)
	if err != nil {
		return fmt.Errorf("delete wsp_variables: %w", err)
	}
	return nil
}

func (r *Repository) ResolveInjectMap(
	ctx context.Context,
	projectID, repositoryID string,
	target variable.ValueTarget,
	ticketID string,
) (map[string]string, error) {
	if projectID == "" || repositoryID == "" {
		return nil, errors.New("project_id and repository_id are required")
	}
	if target == "" {
		target = variable.ValueTargetDevelopment
	}

	if r.Key == "" {
		var sensitiveCount int
		if err := r.pg.Conn(ctx).QueryRowContext(ctx,
			`SELECT COUNT(*)
			 FROM wsp_variables
			 WHERE organization_id = $1
			   AND project_id = $2
			   AND repository_id = $3
			   AND value_target = $4
			   AND sensitive = true`,
			r.org.ID(), projectID, repositoryID, string(target),
		).Scan(&sensitiveCount); err != nil {
			return nil, fmt.Errorf("count sensitive variables: %w", err)
		}
		if sensitiveCount > 0 {
			return nil, errors.New("sensitive variables require project secret key configuration")
		}
	}

	var (
		rows *sql.Rows
		err  error
	)
	if r.Key == "" {
		rows, err = r.pg.Conn(ctx).QueryContext(ctx,
			`SELECT name, sensitive, value, NULL::text
			 FROM wsp_variables
			 WHERE organization_id = $1
			   AND project_id = $2
			   AND repository_id = $3
			   AND value_target = $4
			   AND sensitive = false`,
			r.org.ID(), projectID, repositoryID, string(target),
		)
	} else {
		rows, err = r.pg.Conn(ctx).QueryContext(ctx,
			`SELECT name, sensitive, value,
			        CASE WHEN sensitive THEN pgp_sym_decrypt(ciphertext, $5) ELSE NULL END
			 FROM wsp_variables
			 WHERE organization_id = $1
			   AND project_id = $2
			   AND repository_id = $3
			   AND value_target = $4`,
			r.org.ID(), projectID, repositoryID, string(target), r.Key,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("resolve wsp_variables: %w", err)
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var (
			name      string
			sensitive bool
			value     sql.NullString
			dec       sql.NullString
		)
		if err := rows.Scan(&name, &sensitive, &value, &dec); err != nil {
			return nil, fmt.Errorf("scan resolve wsp_variables: %w", err)
		}
		if sensitive {
			if dec.Valid {
				out[name] = dec.String
			}
		} else if value.Valid {
			out[name] = value.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if ticketID == "" {
		return out, nil
	}

	if r.Key == "" {
		var sensitiveOverlayCount int
		if err := r.pg.Conn(ctx).QueryRowContext(ctx,
			`SELECT COUNT(*)
			 FROM wsp_ticket_variable_overlays
			 WHERE organization_id = $1
			   AND ticket_id = $2
			   AND repository_id = $3
			   AND value_target = $4
			   AND sensitive = true`,
			r.org.ID(), ticketID, repositoryID, string(target),
		).Scan(&sensitiveOverlayCount); err != nil {
			return nil, fmt.Errorf("count sensitive overlays: %w", err)
		}
		if sensitiveOverlayCount > 0 {
			return nil, errors.New("sensitive variables require project secret key configuration")
		}

		ovRows, err := r.pg.Conn(ctx).QueryContext(ctx,
			`SELECT name, sensitive, value, NULL::text
			 FROM wsp_ticket_variable_overlays
			 WHERE organization_id = $1
			   AND ticket_id = $2
			   AND repository_id = $3
			   AND value_target = $4
			   AND sensitive = false`,
			r.org.ID(), ticketID, repositoryID, string(target),
		)
		if err != nil {
			return nil, fmt.Errorf("resolve ticket overlays: %w", err)
		}
		defer ovRows.Close()
		for ovRows.Next() {
			var (
				name      string
				sensitive bool
				value     sql.NullString
				dec       sql.NullString
			)
			if err := ovRows.Scan(&name, &sensitive, &value, &dec); err != nil {
				return nil, fmt.Errorf("scan ticket overlays: %w", err)
			}
			if value.Valid {
				out[name] = value.String
			}
		}
		return out, ovRows.Err()
	}

	ovRows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT name, sensitive, value,
		        CASE WHEN sensitive THEN pgp_sym_decrypt(ciphertext, $5) ELSE NULL END
		 FROM wsp_ticket_variable_overlays
		 WHERE organization_id = $1
		   AND ticket_id = $2
		   AND repository_id = $3
		   AND value_target = $4`,
		r.org.ID(), ticketID, repositoryID, string(target), r.Key,
	)
	if err != nil {
		return nil, fmt.Errorf("resolve ticket overlays: %w", err)
	}
	defer ovRows.Close()
	for ovRows.Next() {
		var (
			name      string
			sensitive bool
			value     sql.NullString
			dec       sql.NullString
		)
		if err := ovRows.Scan(&name, &sensitive, &value, &dec); err != nil {
			return nil, fmt.Errorf("scan ticket overlays: %w", err)
		}
		if sensitive {
			if dec.Valid {
				out[name] = dec.String
			}
		} else if value.Valid {
			out[name] = value.String
		}
	}
	return out, ovRows.Err()
}

type scannable interface {
	Scan(dest ...any) error
}

func scanVariable(row scannable) (variable.Variable, error) {
	var (
		v         variable.Variable
		target    string
		value     sql.NullString
		reference sql.NullString
		keyID     sql.NullString
	)
	if err := row.Scan(
		&v.ID, &v.OrganizationID, &v.ProjectID, &v.RepositoryID, &v.Name, &target, &v.Sensitive,
		&value, &reference, &keyID, &v.CreatedAt, &v.UpdatedAt,
	); err != nil {
		return variable.Variable{}, err
	}
	v.ValueTarget = variable.ValueTarget(target)
	v.ValueTargets = []variable.ValueTarget{v.ValueTarget}
	if v.Sensitive {
		v.Value = ""
		if reference.Valid {
			v.Reference = reference.String
		}
		if keyID.Valid {
			v.KeyID = keyID.String
		}
	} else if value.Valid {
		v.Value = value.String
	}
	return v, nil
}
