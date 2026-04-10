package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/tracker"
	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.SchemaStore = (*Store)(nil)

// Store implements output.SchemaStore backed by SQLite.
type Store struct {
	db *sql.DB
}

// New creates a new Store.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// SaveDiscoveryResult stores raw schema, replaces field+value mappings in a single transaction.
func (s *Store) SaveDiscoveryResult(ctx context.Context, result *tracker.DiscoveryResult) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	now := result.DiscoveredAt.UTC().Format(time.RFC3339Nano)

	// Upsert raw schema
	schemaID := generateID()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO isstracker_schemas (id, isstracker_id, raw_schema, discovered_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (isstracker_id) DO UPDATE SET
			raw_schema = excluded.raw_schema,
			discovered_at = excluded.discovered_at`,
		schemaID, result.TrackerID, string(result.RawSchema), now,
	)
	if err != nil {
		return fmt.Errorf("upsert schema: %w", err)
	}

	// Delete old value mappings (must go first due to FK)
	_, err = tx.ExecContext(ctx, `
		DELETE FROM isstracker_value_mappings
		WHERE field_mapping_id IN (
			SELECT id FROM isstracker_field_mappings WHERE isstracker_id = ?
		)`, result.TrackerID)
	if err != nil {
		return fmt.Errorf("delete old value mappings: %w", err)
	}

	// Delete old field mappings
	_, err = tx.ExecContext(ctx, `
		DELETE FROM isstracker_field_mappings WHERE isstracker_id = ?`, result.TrackerID)
	if err != nil {
		return fmt.Errorf("delete old field mappings: %w", err)
	}

	// Insert new field+value mappings
	for _, fm := range result.FieldMappings {
		mappingID := generateID()
		_, err = tx.ExecContext(ctx, `
			INSERT INTO isstracker_field_mappings
				(id, isstracker_id, internal_field, external_field_key, external_field_path, external_field_type, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			mappingID, result.TrackerID, fm.InternalField,
			fm.ExternalFieldKey, fm.ExternalFieldPath, fm.ExternalFieldType,
			now, now,
		)
		if err != nil {
			return fmt.Errorf("insert field mapping %s: %w", fm.InternalField, err)
		}

		for _, vm := range fm.ValueMappings {
			vmID := generateID()
			_, err = tx.ExecContext(ctx, `
				INSERT INTO isstracker_value_mappings (id, field_mapping_id, external_value, internal_value)
				VALUES (?, ?, ?, ?)`,
				vmID, mappingID, vm.ExternalValue, vm.InternalValue,
			)
			if err != nil {
				return fmt.Errorf("insert value mapping %q: %w", vm.ExternalValue, err)
			}
		}
	}

	return tx.Commit()
}

// GetFieldMappings loads field mappings with their value mappings for a tracker.
func (s *Store) GetFieldMappings(ctx context.Context, trackerID string) ([]tracker.FieldMapping, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, isstracker_id, internal_field, external_field_key, external_field_path, external_field_type
		FROM isstracker_field_mappings
		WHERE isstracker_id = ?`, trackerID)
	if err != nil {
		return nil, fmt.Errorf("query field mappings: %w", err)
	}
	defer rows.Close()

	var mappings []tracker.FieldMapping
	for rows.Next() {
		var fm tracker.FieldMapping
		if err := rows.Scan(&fm.ID, &fm.TrackerID, &fm.InternalField,
			&fm.ExternalFieldKey, &fm.ExternalFieldPath, &fm.ExternalFieldType); err != nil {
			return nil, fmt.Errorf("scan field mapping: %w", err)
		}
		mappings = append(mappings, fm)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Load value mappings for each field mapping
	for i := range mappings {
		vms, err := s.loadValueMappings(ctx, mappings[i].ID)
		if err != nil {
			return nil, fmt.Errorf("load value mappings for %s: %w", mappings[i].InternalField, err)
		}
		mappings[i].ValueMappings = vms
	}

	return mappings, nil
}

func (s *Store) loadValueMappings(ctx context.Context, fieldMappingID string) ([]tracker.ValueMapping, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, field_mapping_id, external_value, internal_value
		FROM isstracker_value_mappings
		WHERE field_mapping_id = ?`, fieldMappingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var vms []tracker.ValueMapping
	for rows.Next() {
		var vm tracker.ValueMapping
		if err := rows.Scan(&vm.ID, &vm.FieldMappingID, &vm.ExternalValue, &vm.InternalValue); err != nil {
			return nil, err
		}
		vms = append(vms, vm)
	}
	return vms, rows.Err()
}

// UpdateProcessableStatuses updates the processable_statuses JSON on the isstrackers row.
func (s *Store) UpdateProcessableStatuses(ctx context.Context, trackerID string, statuses []string) error {
	statusesJSON, err := json.Marshal(statuses)
	if err != nil {
		return fmt.Errorf("marshal statuses: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = s.db.ExecContext(ctx, `
		UPDATE isstrackers SET processable_statuses = ?, updated_at = ?
		WHERE id = ?`,
		string(statusesJSON), now, trackerID,
	)
	if err != nil {
		return fmt.Errorf("update processable statuses: %w", err)
	}
	return nil
}

func generateID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
