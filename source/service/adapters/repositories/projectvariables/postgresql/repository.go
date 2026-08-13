// Package postgresql is the [output.VariableRepository] adapter backed by
// wsp_variables (one row per name × value_target) + ticket overlays on resolve.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/application/library/integrationrefs"
	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.VariableRepository = (*Repository)(nil)

// Repository encrypts sensitive values via pgcrypto when a key is configured.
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
		        v.value,
		        CASE WHEN v.sensitive THEN 'vault://naoki/' || s.id::text ELSE NULL END,
		        s.key_id, v.source_kind, v.created_at, v.updated_at
		 FROM wsp_variables v
		 LEFT JOIN wsp_vault_secrets s
		   ON s.organization_id=v.organization_id AND s.id=v.vault_secret_id
		  AND s.owner_kind='project_variable' AND s.owner_id=v.id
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
		`SELECT v.id, v.organization_id, v.project_id, v.repository_id, v.name, v.value_target, v.sensitive,
		        v.value,
		        CASE WHEN v.sensitive THEN 'vault://naoki/' || s.id::text ELSE NULL END,
		        s.key_id, v.source_kind, v.created_at, v.updated_at
		 FROM wsp_variables v
		 LEFT JOIN wsp_vault_secrets s
		   ON s.organization_id=v.organization_id AND s.id=v.vault_secret_id
		  AND s.owner_kind='project_variable' AND s.owner_id=v.id
		 WHERE v.organization_id = $1 AND v.project_id = $2 AND v.repository_id = $3
		   AND v.name = $4 AND v.value_target = $5`,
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
		lockKey := fmt.Sprintf("%s:%s:%s:%s:%s", r.org.ID(), v.ProjectID, v.RepositoryID, v.Name, target)
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
			return fmt.Errorf("lock variable identity: %w", err)
		}

		var variableID string
		var existingSensitive sql.NullBool
		lockErr := tx.QueryRowContext(ctx,
			`SELECT id, sensitive FROM wsp_variables
			 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
			   AND name = $4 AND value_target = $5
			 FOR UPDATE`,
			r.org.ID(), v.ProjectID, v.RepositoryID, v.Name, string(target),
		).Scan(&variableID, &existingSensitive)
		if lockErr != nil && !errors.Is(lockErr, sql.ErrNoRows) {
			return fmt.Errorf("lock wsp_variables: %w", lockErr)
		}
		if lockErr == nil && existingSensitive.Bool && !v.Sensitive {
			return variable.ErrSensitiveOneWay
		}
		if errors.Is(lockErr, sql.ErrNoRows) {
			if err := tx.QueryRowContext(ctx, `SELECT uuidv7()`).Scan(&variableID); err != nil {
				return fmt.Errorf("allocate variable id: %w", err)
			}
		}

		if v.Sensitive {
			purpose := "runtime_value"
			if sourceKind(v) == string(variable.SourceKindIntegrationTemplate) {
				purpose = "reference_template"
			}
			var secretID string
			err = tx.QueryRowContext(ctx, `INSERT INTO wsp_vault_secrets (
				organization_id,project_id,owner_kind,owner_id,purpose,ciphertext,key_id
			) VALUES ($1,$2,'project_variable',$3,$4,pgp_sym_encrypt($5,$6),$7)
			ON CONFLICT(organization_id,owner_kind,owner_id,purpose) DO UPDATE SET
				ciphertext=EXCLUDED.ciphertext,key_id=EXCLUDED.key_id,rotated_at=now()
			RETURNING id`, r.org.ID(), v.ProjectID, variableID, purpose, cleartext, r.Key, r.KeyID).Scan(&secretID)
			if err != nil {
				return fmt.Errorf("upsert variable vault secret: %w", err)
			}
			_, err = tx.ExecContext(ctx,
				`INSERT INTO wsp_variables (
					organization_id, id, project_id, repository_id, name, value_target, sensitive,
					value, reference, ciphertext, key_id, source_kind, vault_secret_id, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5, $6, true,
					NULL, NULL, NULL, NULL, $7, $8, now(), now()
				)
				ON CONFLICT (organization_id, project_id, repository_id, name, value_target) DO UPDATE SET
					sensitive  = true,
					value      = NULL,
					reference  = NULL,
					ciphertext = NULL,
					key_id     = NULL,
					source_kind = EXCLUDED.source_kind,
					vault_secret_id = EXCLUDED.vault_secret_id,
					updated_at = now()`,
				r.org.ID(), variableID, v.ProjectID, v.RepositoryID, v.Name, string(target), sourceKind(v), secretID,
			)
			if err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM wsp_vault_secrets
					WHERE organization_id=$1 AND owner_kind='project_variable' AND owner_id=$2
					  AND purpose<>$3`, r.org.ID(), variableID, purpose)
			}
		} else {
			res, execErr := tx.ExecContext(ctx,
				`INSERT INTO wsp_variables (
					organization_id, id, project_id, repository_id, name, value_target, sensitive,
					value, reference, ciphertext, key_id, source_kind, vault_secret_id, created_at, updated_at
				) VALUES (
					$1, $2, $3, $4, $5, $6, false,
					$7, NULL, NULL, NULL, $8, NULL, now(), now()
				)
				ON CONFLICT (organization_id, project_id, repository_id, name, value_target) DO UPDATE SET
					sensitive  = false,
					value      = EXCLUDED.value,
					reference  = NULL,
					ciphertext = NULL,
					key_id     = NULL,
					source_kind = EXCLUDED.source_kind,
					vault_secret_id = NULL,
					updated_at = now()
				WHERE wsp_variables.sensitive = false`,
				r.org.ID(), variableID, v.ProjectID, v.RepositoryID, v.Name, string(target), cleartext, sourceKind(v),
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
		if v.SourceKind != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM wsp_variable_integration_references WHERE organization_id=$1 AND variable_id=$2`, r.org.ID(), variableID); err != nil {
				return fmt.Errorf("delete variable integration references: %w", err)
			}
			for _, ref := range v.IntegrationReferences {
				if _, err := tx.ExecContext(ctx, `INSERT INTO wsp_variable_integration_references (organization_id,project_id,variable_id,ordinal,integration_resource_id,output_key) VALUES ($1,$2,$3,$4,$5,$6)`, r.org.ID(), v.ProjectID, variableID, ref.Ordinal, ref.ResourceID, ref.OutputKey); err != nil {
					return fmt.Errorf("insert variable integration reference: %w", err)
				}
			}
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
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var variableID sql.NullString
	err = tx.QueryRowContext(ctx, `DELETE FROM wsp_variables
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		   AND name = $4 AND value_target = $5 RETURNING id`,
		r.org.ID(), projectID, repositoryID, name, string(target)).Scan(&variableID)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return fmt.Errorf("delete wsp_variables: %w", err)
	}
	if variableID.Valid {
		if _, err := tx.ExecContext(ctx, `DELETE FROM wsp_vault_secrets
			WHERE organization_id=$1 AND owner_kind='project_variable' AND owner_id=$2`, r.org.ID(), variableID.String); err != nil {
			return fmt.Errorf("delete variable vault secret: %w", err)
		}
	}
	return tx.Commit()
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
			        CASE WHEN v.sensitive THEN pgp_sym_decrypt(s.ciphertext, $5) ELSE NULL END
			 FROM wsp_variables v
			 LEFT JOIN wsp_vault_secrets s
			   ON s.organization_id=v.organization_id AND s.id=v.vault_secret_id
			  AND s.owner_kind='project_variable' AND s.owner_id=v.id
			 WHERE v.organization_id = $1
			   AND v.project_id = $2
			   AND v.repository_id = $3
			   AND v.value_target = $4`,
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

func (r *Repository) ResolveVariablePlan(
	ctx context.Context,
	projectID, repositoryID string,
	target variable.ValueTarget,
	ticketID string,
) (variable.ResolutionPlan, error) {
	resolved, err := r.ResolveInjectMap(ctx, projectID, repositoryID, target, ticketID)
	if err != nil {
		return variable.ResolutionPlan{}, err
	}
	if target == "" {
		target = variable.ValueTargetDevelopment
	}
	if r.Key == "" {
		var sensitiveTemplates int
		if err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT count(*) FROM wsp_variables WHERE organization_id=$1 AND project_id=$2 AND repository_id=$3 AND value_target=$4 AND source_kind='integration_template' AND sensitive`, r.org.ID(), projectID, repositoryID, string(target)).Scan(&sensitiveTemplates); err != nil {
			return variable.ResolutionPlan{}, err
		}
		if sensitiveTemplates > 0 {
			return variable.ResolutionPlan{}, errors.New("sensitive integration templates require project secret key configuration")
		}
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT v.id,v.name,v.sensitive,v.source_kind,
		COALESCE(v.value,CASE WHEN v.sensitive THEN pgp_sym_decrypt(s.ciphertext,$5) ELSE '' END),
		COALESCE(x.ordinal,-1),COALESCE(x.integration_resource_id::text,''),COALESCE(ir.slug,''),
		COALESCE(ir.provider,''),COALESCE(x.output_key,'')
		FROM wsp_variables v
		LEFT JOIN wsp_vault_secrets s
		  ON s.organization_id=v.organization_id AND s.id=v.vault_secret_id
		 AND s.owner_kind='project_variable' AND s.owner_id=v.id
		LEFT JOIN wsp_variable_integration_references x
		  ON x.organization_id=v.organization_id AND x.variable_id=v.id
		LEFT JOIN wsp_integration_resources ir
		  ON ir.organization_id=x.organization_id AND ir.id=x.integration_resource_id
		WHERE v.organization_id=$1 AND v.project_id=$2 AND v.repository_id=$3 AND v.value_target=$4
		ORDER BY v.name,x.ordinal`, r.org.ID(), projectID, repositoryID, string(target), r.Key)
	if err != nil {
		return variable.ResolutionPlan{}, fmt.Errorf("resolve variable plan: %w", err)
	}
	defer rows.Close()
	byID := map[string]*variable.Variable{}
	var order []string
	for rows.Next() {
		var id, name, source, value, resourceID, slug, provider, outputKey string
		var sensitive bool
		var ordinal int
		if err := rows.Scan(&id, &name, &sensitive, &source, &value, &ordinal, &resourceID, &slug, &provider, &outputKey); err != nil {
			return variable.ResolutionPlan{}, err
		}
		item := byID[id]
		if item == nil {
			item = &variable.Variable{ID: id, ProjectID: projectID, RepositoryID: repositoryID, Name: name, ValueTarget: target, Sensitive: sensitive, SourceKind: variable.SourceKind(source), Value: value}
			byID[id] = item
			order = append(order, id)
		}
		if ordinal >= 0 {
			descriptor, _ := integrationrefs.Descriptor(integration.Provider(provider), outputKey)
			item.IntegrationReferences = append(item.IntegrationReferences, integration.Reference{
				Ordinal: ordinal, ResourceID: resourceID, ResourceSlug: slug,
				Provider: integration.Provider(provider), OutputKey: outputKey, Sensitive: descriptor.Sensitive,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return variable.ResolutionPlan{}, err
	}
	type overlaySlot struct {
		sensitive bool
	}
	overlays := map[string]overlaySlot{}
	if ticketID != "" {
		overlayRows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT name,sensitive
			FROM wsp_ticket_variable_overlays
			WHERE organization_id=$1 AND ticket_id=$2 AND repository_id=$3 AND value_target=$4`,
			r.org.ID(), ticketID, repositoryID, string(target))
		if err != nil {
			return variable.ResolutionPlan{}, fmt.Errorf("resolve variable plan overlays: %w", err)
		}
		for overlayRows.Next() {
			var name string
			var slot overlaySlot
			if err := overlayRows.Scan(&name, &slot.sensitive); err != nil {
				_ = overlayRows.Close()
				return variable.ResolutionPlan{}, err
			}
			overlays[name] = slot
		}
		if err := overlayRows.Err(); err != nil {
			_ = overlayRows.Close()
			return variable.ResolutionPlan{}, err
		}
		if err := overlayRows.Close(); err != nil {
			return variable.ResolutionPlan{}, err
		}
	}
	plan := variable.ResolutionPlan{Variables: make([]variable.Variable, 0, len(order))}
	consumedOverlays := map[string]struct{}{}
	for _, id := range order {
		item := *byID[id]
		if slot, ok := overlays[item.Name]; ok {
			item.Sensitive = slot.sensitive
			item.SourceKind = variable.SourceKindLiteral
			if slot.sensitive {
				item.SourceKind = variable.SourceKindVaultSecret
			}
			item.Value = resolved[item.Name]
			item.IntegrationReferences = nil
			consumedOverlays[item.Name] = struct{}{}
		} else if overlay, ok := resolved[item.Name]; ok && item.SourceKind != variable.SourceKindIntegrationTemplate {
			item.Value = overlay
		}
		plan.Variables = append(plan.Variables, item)
	}
	for name, slot := range overlays {
		if _, exists := consumedOverlays[name]; exists {
			continue
		}
		source := variable.SourceKindLiteral
		if slot.sensitive {
			source = variable.SourceKindVaultSecret
		}
		plan.Variables = append(plan.Variables, variable.Variable{
			ProjectID: projectID, RepositoryID: repositoryID, Name: name,
			ValueTarget: target, Sensitive: slot.sensitive, SourceKind: source, Value: resolved[name],
		})
	}
	return plan, nil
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
		source    string
	)
	if err := row.Scan(
		&v.ID, &v.OrganizationID, &v.ProjectID, &v.RepositoryID, &v.Name, &target, &v.Sensitive,
		&value, &reference, &keyID, &source, &v.CreatedAt, &v.UpdatedAt,
	); err != nil {
		return variable.Variable{}, err
	}
	v.ValueTarget = variable.ValueTarget(target)
	v.SourceKind = variable.SourceKind(source)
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

func sourceKind(v variable.Variable) string {
	if v.SourceKind != "" {
		return string(v.SourceKind)
	}
	if len(v.IntegrationReferences) > 0 {
		return string(variable.SourceKindIntegrationTemplate)
	}
	if v.Sensitive {
		return string(variable.SourceKindVaultSecret)
	}
	return string(variable.SourceKindLiteral)
}
