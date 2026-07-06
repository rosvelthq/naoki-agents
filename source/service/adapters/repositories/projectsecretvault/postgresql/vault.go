// Package postgresql is the interim [output.ProjectSecretVault]
// adapter, encrypting cleartext at rest with pgcrypto's
// pgp_sym_encrypt. The symmetric key lives in Supabase Vault and is
// supplied to the adapter at startup; the adapter never writes it
// anywhere observable.
//
// This is the seam the spec calls out: when execution lands on ECS
// and AWS KMS becomes available, a sibling adapter implements the
// same [output.ProjectSecretVault] port with envelope encryption,
// per-decrypt audit logs, and IAM-bound access. Callers do not move.
//
// Spec: .context/plan/IP-184/17-env-and-secrets.md
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

// Vault encrypts secrets via pgcrypto. The KeyID identifies the encryption
// key version; rotating to a new key creates a new Vault with a different
// KeyID and re-encrypts rows lazily on next Put.
type Vault struct {
	pg  *postgresql.Client
	org input.CurrentOrganization

	// Key is the pgp_sym_encrypt symmetric key fetched from Supabase
	// Vault at startup. Treated as opaque bytes; never logged.
	Key string

	// KeyID is the human-readable identifier of the current key
	// version (e.g. "v1"). Persisted alongside ciphertext so rotation
	// is auditable.
	KeyID string
}

var _ output.ProjectSecretVault = (*Vault)(nil)

// ValidateKeyConfig reports whether key/keyID form a usable vault
// configuration. Call it at boot so a bad configuration fails startup
// instead of the first request that touches the vault.
func ValidateKeyConfig(key, keyID string) error {
	if key == "" {
		return errors.New("encryption key is required")
	}
	if keyID == "" {
		return errors.New("key id is required")
	}
	return nil
}

// New constructs the vault. key and keyID are required; the adapter
// will not encrypt with an empty key.
func New(pg *postgresql.Client, org input.CurrentOrganization, key, keyID string) (*Vault, error) {
	if err := ValidateKeyConfig(key, keyID); err != nil {
		return nil, err
	}
	return &Vault{pg: pg, org: org, Key: key, KeyID: keyID}, nil
}

func (v *Vault) ListMetadata(ctx context.Context, projectID string) ([]projectenv.SecretMetadata, error) {
	if projectID == "" {
		return nil, errors.New("project_id is required")
	}
	rows, err := v.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, project_id, name, reference, key_id, created_at, rotated_at
		 FROM wsp_secrets
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY name`,
		v.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query project_secrets metadata: %w", err)
	}
	defer rows.Close()

	var out []projectenv.SecretMetadata
	for rows.Next() {
		var (
			m         projectenv.SecretMetadata
			rotatedAt sql.NullTime
		)
		if err := rows.Scan(&m.ID, &m.OrganizationID, &m.ProjectID, &m.Name, &m.Reference, &m.KeyID, &m.CreatedAt, &rotatedAt); err != nil {
			return nil, fmt.Errorf("scan project_secrets metadata: %w", err)
		}
		if rotatedAt.Valid {
			t := rotatedAt.Time
			m.RotatedAt = &t
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (v *Vault) Resolve(ctx context.Context, projectID string, refs []string) (output.ResolveResult, error) {
	if projectID == "" {
		return output.ResolveResult{}, errors.New("project_id is required")
	}
	if len(refs) == 0 {
		return output.ResolveResult{Values: map[string]string{}}, nil
	}

	// Build `reference IN ($4, $5, ...)` with one placeholder per
	// reference. Keeps the adapter portable across pgx / pq without
	// depending on a driver-specific array marshaller.
	args := make([]any, 0, 3+len(refs))
	args = append(args, v.org.ID(), projectID, v.Key)
	placeholders := make([]string, len(refs))
	for i, ref := range refs {
		placeholders[i] = fmt.Sprintf("$%d", i+4)
		args = append(args, ref)
	}
	query := fmt.Sprintf(
		`SELECT reference, pgp_sym_decrypt(ciphertext, $3)
		 FROM wsp_secrets
		 WHERE organization_id = $1 AND project_id = $2 AND reference IN (%s)`,
		strings.Join(placeholders, ", "),
	)

	rows, err := v.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return output.ResolveResult{}, fmt.Errorf("query project_secrets: %w", err)
	}
	defer rows.Close()

	values := make(map[string]string, len(refs))
	for rows.Next() {
		var ref, val string
		if err := rows.Scan(&ref, &val); err != nil {
			return output.ResolveResult{}, fmt.Errorf("scan project_secrets: %w", err)
		}
		values[ref] = val
	}
	if err := rows.Err(); err != nil {
		return output.ResolveResult{}, fmt.Errorf("iter project_secrets: %w", err)
	}

	var missing []string
	for _, ref := range refs {
		if _, ok := values[ref]; !ok {
			missing = append(missing, ref)
		}
	}
	sort.Strings(missing)

	return output.ResolveResult{Values: values, Missing: missing}, nil
}

func (v *Vault) Put(ctx context.Context, projectID, name, reference, value string) error {
	if projectID == "" || name == "" || reference == "" {
		return errors.New("project_id, name, and reference are required")
	}
	if value == "" {
		return errors.New("value must not be empty")
	}
	_, err := v.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_secrets
		    (organization_id, project_id, name, reference, ciphertext, key_id, created_at)
		 VALUES ($1, $2, $3, $4, pgp_sym_encrypt($5, $6), $7, now())
		 ON CONFLICT (organization_id, project_id, name) DO UPDATE SET
		    reference  = EXCLUDED.reference,
		    ciphertext = EXCLUDED.ciphertext,
		    key_id     = EXCLUDED.key_id,
		    rotated_at = now()`,
		v.org.ID(), projectID, name, reference, value, v.Key, v.KeyID,
	)
	if err != nil {
		return fmt.Errorf("upsert project_secrets: %w", err)
	}
	return nil
}

func (v *Vault) Delete(ctx context.Context, projectID, name string) error {
	if projectID == "" || name == "" {
		return errors.New("project_id and name are required")
	}
	_, err := v.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM wsp_secrets
		 WHERE organization_id = $1 AND project_id = $2 AND name = $3`,
		v.org.ID(), projectID, name,
	)
	if err != nil {
		return fmt.Errorf("delete project_secrets: %w", err)
	}
	return nil
}
