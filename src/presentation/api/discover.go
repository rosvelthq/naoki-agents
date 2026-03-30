package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/ports"

	notion "naokiagents/infrastructure/notion"
)

// discoverSchema delegates schema discovery to the DiscoverSchema use case when
// an LLM is available, or falls back to storing just the raw schema.
func discoverSchema(ctx context.Context, db *sql.DB, client *notion.Client, schemaStore ports.SchemaStore, llm ports.LLMClient, logger ports.Logger, tracker ports.IssueTracker, trackerID, dashboardID string) error {
	if llm != nil {
		uc := usecases.NewDiscoverSchema(tracker, schemaStore, llm, logger)
		return uc.Execute(ctx, trackerID, dashboardID)
	}

	// Graceful degradation: store raw schema without field mappings
	if logger != nil {
		logger.Warn("no LLM configured, storing raw schema only — run with NAOKI_ENVS__DEEPSEEK_API_KEY to enable schema discovery")
	}

	database, err := client.GetDatabase(ctx, dashboardID)
	if err != nil {
		return fmt.Errorf("fetch database schema: %w", err)
	}

	rawSchema, err := json.Marshal(database.Properties)
	if err != nil {
		return fmt.Errorf("marshal schema: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	schemaID := generateID()
	_, err = db.ExecContext(ctx, `
		INSERT INTO isstracker_schemas (id, isstracker_id, raw_schema, discovered_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (isstracker_id) DO UPDATE SET
			raw_schema = excluded.raw_schema,
			discovered_at = excluded.discovered_at`,
		schemaID, trackerID, string(rawSchema), now,
	)
	if err != nil {
		return fmt.Errorf("store schema: %w", err)
	}

	return nil
}
