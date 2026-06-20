package updateplan

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "update_plan"

// Status values for a single plan step.
const (
	StatusPending    = "pending"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Maintain a short, ordered checklist for the current ticket and work through it ONE step at a time. " +
			"Call this first to lay out the plan, then call it again after each step to mark progress. " +
			"Keep exactly one step `in_progress` at a time; mark a step `completed` only once its work is actually done and validated. " +
			"Does not exit the loop — it records the plan and echoes the current checklist back to you.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"explanation": {
					Type:        definition.SchemaString,
					Description: "Optional one-line note on what changed in the plan (e.g. why a step was added or reordered).",
				},
				"plan": {
					Type:        definition.SchemaArray,
					Description: "The full, ordered checklist. Always send every step, not just the changed one. Prefer 3–8 concrete steps for one screen/feature.",
					MinItems:    definition.Ptr(1),
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"step": {
								Type:        definition.SchemaString,
								Description: "Concrete, action-oriented step (e.g. \"Build VideoBackground component with rAF fade\").",
							},
							"status": {
								Type:        definition.SchemaString,
								Description: "One of: pending, in_progress, completed.",
								Enum:        []any{StatusPending, StatusInProgress, StatusCompleted},
							},
						},
						Required:             []string{"step", "status"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
			},
			Required:             []string{"plan"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
