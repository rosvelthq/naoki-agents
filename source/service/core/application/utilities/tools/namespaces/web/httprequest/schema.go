package httprequest

import (
	"naokiagents/service/core/application/utilities/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "http_request"

const (
	defaultTimeoutSeconds = 30
	maxTimeoutSeconds     = 120
)

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Send an HTTP request from inside a workspace (curl/wget/PowerShell). " +
			"Runs in the workspace container. SSRF guard: localhost and private-network URLs are rejected before exec.",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"method":    {Type: definition.SchemaString, Description: "HTTP method such as GET, POST, PUT, PATCH, DELETE."},
				"url":       {Type: definition.SchemaString, Description: "Absolute URL (http or https)."},
				"body":      {Type: definition.SchemaString, Description: "Optional request body."},
				"headers": {
					Type:                 definition.SchemaObject,
					Description:          "Optional request headers as string map.",
					AdditionalProperties: definition.Ptr(true),
				},
				"timeout_seconds": {
					Type:    definition.SchemaInteger,
					Minimum: definition.Ptr(1.0),
					Maximum: definition.Ptr(float64(maxTimeoutSeconds)),
					Default: float64(defaultTimeoutSeconds),
				},
			},
			Required:             []string{"workspace", "method", "url"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
