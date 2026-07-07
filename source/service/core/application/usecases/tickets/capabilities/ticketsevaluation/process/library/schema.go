package library

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const submitEvaluationToolName = "submit_evaluation"

var (
	effortEnum  = []any{"LIGHT", "MODERATE", "HEAVY"}
	verdictEnum = []any{"EXECUTE", "DECOMPOSE", "AMBIGUOUS", "UNWORKABLE"}
)

func submitEvaluationToolDefinition() definition.ToolDefinition {
	return definition.ToolDefinition{
		Name:        submitEvaluationToolName,
		Description: "Submit final evaluation JSON with tickets[].",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"tickets": {
					Type: definition.SchemaArray,
					Items: &definition.ToolSchema{
						Type: definition.SchemaObject,
						Properties: map[string]*definition.ToolSchema{
							"ticket_id":  {Type: definition.SchemaString},
							"effort":     {Type: definition.SchemaString, Enum: effortEnum},
							"verdict":    {Type: definition.SchemaString, Enum: verdictEnum},
							"confidence": {Type: definition.SchemaInteger, Minimum: definition.Ptr(0.0), Maximum: definition.Ptr(100.0)},
							"summary":    {Type: definition.SchemaString},
							"reasoning":  {Type: definition.SchemaString},
						},
						Required:             []string{"ticket_id", "effort", "verdict", "confidence", "summary", "reasoning"},
						AdditionalProperties: definition.Ptr(false),
					},
				},
			},
			Required:             []string{"tickets"},
			AdditionalProperties: definition.Ptr(false),
		},
	}
}

// SubmitEvaluationSchema returns the typed tool schema for submit_evaluation.
func SubmitEvaluationSchema() output.ToolSchema {
	return definition.MustOutput(submitEvaluationToolDefinition())
}
