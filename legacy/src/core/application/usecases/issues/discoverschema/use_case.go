package discoverschema

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/tracker"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// DiscoverSchema is the use case that fetches a tracker's raw schema,
// sends it to the LLM for intelligent field mapping, and persists the result.
type DiscoverSchema struct {
	tracker     output.IssueTracker
	schemaStore output.SchemaStore
	llm         output.LLMClient
	logger      output.Logger
}

// NewDiscoverSchema creates a new DiscoverSchema use case.
func NewDiscoverSchema(tracker output.IssueTracker, schemaStore output.SchemaStore, llm output.LLMClient, logger output.Logger) *DiscoverSchema {
	return &DiscoverSchema{
		tracker:     tracker,
		schemaStore: schemaStore,
		llm:         llm,
		logger:      logger,
	}
}

const discoverSchemaSystemPrompt = `You are a schema-mapping assistant. Given a raw property schema from an issue tracker, map each property to at most one internal field.

Internal fields and their types:
- title (string): The issue title
- description (string): The issue description/body
- status (enum): Issue status — allowed internal values: backlog, todo, in_progress, done, cancelled
- priority (enum): Issue priority — allowed internal values: "0" (low), "1" (medium), "2" (high), "3" (urgent). Always use strings, never numbers.
- due_date (date): The issue due date
- assignee (people): The assigned person
- comments (string): Issue comments
- external_id (string): External identifier

The external_field_type MUST be one of: string, number, date, datetime, boolean, enum, array, object, rich_text, people, url.
Use "string" for title/text/url/email/phone types. Use "enum" for select/status/multi_select types. Use "people" for people/person types.

Rules:
1. Map each external property to at most one internal field based on name, type, and semantics.
2. For status enum fields: map each option to one of: backlog, todo, in_progress, done, cancelled.
3. For priority enum fields: map each option to one of: "0", "1", "2", "3" (as strings).
4. Identify processable_statuses: external status values that mean "ready for the agent to pick up" (typically "To Do" or equivalent). Do NOT include "Backlog" — it means "not ready yet".
5. Handle any language or naming convention (e.g., Spanish, Portuguese, abbreviations).
6. Return ONLY raw JSON, no markdown fences, no explanation.
7. All values in value_mappings must be strings, never numbers.`

const discoverSchemaUserPromptTemplate = `Map this issue tracker schema to the internal fields.

Raw schema:
%s

Return JSON in this exact format:
{
  "field_mappings": [
    {
      "internal_field": "status",
      "external_field_key": "Status",
      "external_field_path": "properties.Status",
      "external_field_type": "enum",
      "value_mappings": [
        {"external_value": "To Do", "internal_value": "todo"}
      ]
    }
  ],
  "processable_statuses": ["To Do"]
}`

// flexString accepts both JSON strings and numbers, normalizing to a string.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	// Try string first
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	// Fall back to number
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexString(n.String())
		return nil
	}
	return fmt.Errorf("flexString: cannot unmarshal %s", string(b))
}

// llmDiscoveryResponse is the expected JSON structure from the LLM.
type llmDiscoveryResponse struct {
	FieldMappings []struct {
		InternalField     string `json:"internal_field"`
		ExternalFieldKey  string `json:"external_field_key"`
		ExternalFieldPath string `json:"external_field_path"`
		ExternalFieldType string `json:"external_field_type"`
		ValueMappings     []struct {
			ExternalValue string     `json:"external_value"`
			InternalValue flexString `json:"internal_value"`
		} `json:"value_mappings"`
	} `json:"field_mappings"`
	ProcessableStatuses []string `json:"processable_statuses"`
}

// normalizeFieldType maps raw tracker type names to the valid set stored in the DB.
// The DB CHECK constraint allows: string, number, date, datetime, boolean, enum,
// array, object, rich_text, people, url.
func normalizeFieldType(t string) string {
	switch t {
	case "string", "number", "date", "datetime", "boolean",
		"enum", "array", "object", "rich_text", "people", "url":
		return t
	case "title", "email", "phone_number":
		return "string"
	case "select", "status", "multi_select":
		return "enum"
	case "created_time", "last_edited_time":
		return "date"
	case "checkbox":
		return "boolean"
	case "created_by", "last_edited_by", "person":
		return "people"
	default:
		return "string"
	}
}

// Execute runs the schema discovery flow.
func (uc *DiscoverSchema) Execute(ctx context.Context, trackerID, dashboardID string) error {
	// 1. Fetch raw schema from the tracker
	rawSchema, err := uc.tracker.GetSchema(ctx, dashboardID)
	if err != nil {
		return fmt.Errorf("fetch schema: %w", err)
	}

	uc.logger.Info("fetched tracker schema", ports.F("tracker_id", trackerID), ports.F("schema_bytes", len(rawSchema)))

	// 2. Build messages and call the LLM
	messages := []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: discoverSchemaSystemPrompt},
		{Role: ports.RoleUser, Content: fmt.Sprintf(discoverSchemaUserPromptTemplate, string(rawSchema))},
	}

	resp, err := uc.llm.SendMessage(ctx, messages, nil, ports.LLMOptions{Temperature: 0.0})
	if err != nil {
		return fmt.Errorf("llm send message: %w", err)
	}

	// 3. Parse LLM response
	var llmResp llmDiscoveryResponse
	if err := json.Unmarshal([]byte(resp.Content), &llmResp); err != nil {
		return fmt.Errorf("parse llm response: %w (content: %s)", err, resp.Content)
	}

	// 4. Convert to domain types
	now := time.Now().UTC()
	result := &tracker.DiscoveryResult{
		TrackerID:           trackerID,
		RawSchema:           rawSchema,
		ProcessableStatuses: llmResp.ProcessableStatuses,
		DiscoveredAt:        now,
	}

	for _, fm := range llmResp.FieldMappings {
		mapping := tracker.FieldMapping{
			TrackerID:         trackerID,
			InternalField:     fm.InternalField,
			ExternalFieldKey:  fm.ExternalFieldKey,
			ExternalFieldPath: fm.ExternalFieldPath,
			ExternalFieldType: normalizeFieldType(fm.ExternalFieldType),
		}
		for _, vm := range fm.ValueMappings {
			mapping.ValueMappings = append(mapping.ValueMappings, tracker.ValueMapping{
				ExternalValue: vm.ExternalValue,
				InternalValue: string(vm.InternalValue),
			})
		}
		result.FieldMappings = append(result.FieldMappings, mapping)
	}

	// 5. Persist
	if err := uc.schemaStore.SaveDiscoveryResult(ctx, result); err != nil {
		return fmt.Errorf("save discovery result: %w", err)
	}

	// 6. Update processable statuses on the tracker record
	if len(result.ProcessableStatuses) > 0 {
		if err := uc.schemaStore.UpdateProcessableStatuses(ctx, trackerID, result.ProcessableStatuses); err != nil {
			return fmt.Errorf("update processable statuses: %w", err)
		}
	}

	uc.logger.Info("schema discovery complete",
		ports.F("tracker_id", trackerID),
		ports.F("field_mappings", len(result.FieldMappings)),
		ports.F("processable_statuses", result.ProcessableStatuses),
	)

	return nil
}
