package hatsu2

import (
	"encoding/json"

	"naokiagents/core/domain/tool"
)

func virtualTools() []tool.Tool {
	return []tool.Tool{
		{
			Name:        "done",
			Description: "Signal that the task is complete. Provide a summary of what was accomplished.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"summary": {
						"type": "string",
						"description": "Summary of what was accomplished"
					}
				},
				"required": ["summary"]
			}`)),
		},
		{
			Name:        "return_to_author",
			Description: "Signal that the task needs clarification from the author and cannot be completed as-is.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"reason": {
						"type": "string",
						"description": "Why the task needs to be returned to the author"
					}
				},
				"required": ["reason"]
			}`)),
		},
	}
}
