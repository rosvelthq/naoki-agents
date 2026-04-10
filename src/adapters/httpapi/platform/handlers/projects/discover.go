package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	notiontracker "naokiagents/adapters/issuetracker/notion"
	"naokiagents/core/application/usecases/issues/discoverschema"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports/output"
	notioninfra "naokiagents/infrastructure/notion"
)

// discoverTrackerSchema runs schema discovery for the given tracker within
// project p. It creates the necessary infrastructure adapters on the fly.
func discoverTrackerSchema(ctx context.Context, h *Handler, adapter, dashboardID string, p *project.Project) error {
	var trackerID string
	for _, t := range p.IssueTrackers {
		if t.Type == adapter && t.DashboardID == dashboardID {
			trackerID = t.ID
			break
		}
	}
	if trackerID == "" {
		return fmt.Errorf("tracker not found after add")
	}

	switch adapter {
	case "notion", "":
		if h.notionToken == "" {
			return fmt.Errorf("NAOKI_ENVS__NOTION_TOKEN required for schema discovery")
		}
		client := notioninfra.NewClient(notioninfra.Config{Token: h.notionToken})
		tracker := notiontracker.NewTracker(client, notiontracker.DefaultConfig())
		return discoverSchema(ctx, h.db, client, h.schemaStore, h.llm, h.logger, tracker, trackerID, dashboardID)
	default:
		return fmt.Errorf("schema discovery not supported for %s", adapter)
	}
}

// discoverSchema delegates to the DiscoverSchema use case when an LLM is
// available, or falls back to storing just the raw schema.
func discoverSchema(ctx context.Context, db *sql.DB, client *notioninfra.Client, schemaStore output.SchemaStore, llm output.LLMClient, logger output.Logger, tracker output.IssueTracker, trackerID, dashboardID string) error {
	if llm != nil {
		uc := discoverschema.NewDiscoverSchema(tracker, schemaStore, llm, logger)
		return uc.Execute(ctx, trackerID, dashboardID)
	}

	// Graceful degradation: store raw schema without field mappings.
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
