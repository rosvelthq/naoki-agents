package definition

// ToolDefinition describes one callable tool in a provider-agnostic format.
type ToolDefinition struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Parameters  ToolSchema `json:"parameters"`
}

type ToolSchemaType string

const (
	SchemaObject  ToolSchemaType = "object"
	SchemaString  ToolSchemaType = "string"
	SchemaInteger ToolSchemaType = "integer"
	SchemaNumber  ToolSchemaType = "number"
	SchemaBoolean ToolSchemaType = "boolean"
	SchemaArray   ToolSchemaType = "array"
)

// ToolSchema is a portable subset of JSON Schema for tool parameters.
type ToolSchema struct {
	Type        ToolSchemaType `json:"type,omitempty"`
	Description string         `json:"description,omitempty"`

	Properties           map[string]*ToolSchema `json:"properties,omitempty"`
	Required             []string               `json:"required,omitempty"`
	AdditionalProperties *bool                  `json:"additionalProperties,omitempty"`

	Items    *ToolSchema `json:"items,omitempty"`
	MinItems *int        `json:"minItems,omitempty"`
	MaxItems *int        `json:"maxItems,omitempty"`

	MinLength *int   `json:"minLength,omitempty"`
	MaxLength *int   `json:"maxLength,omitempty"`
	Pattern   string `json:"pattern,omitempty"`
	Format    string `json:"format,omitempty"`

	Minimum *float64 `json:"minimum,omitempty"`
	Maximum *float64 `json:"maximum,omitempty"`

	Enum     []any `json:"enum,omitempty"`
	Default  any   `json:"default,omitempty"`
	Nullable bool  `json:"nullable,omitempty"`
}

func Ptr[T any](v T) *T { return &v }

// WorkspaceField is the standard workspace selector on workspace-bound tools.
var WorkspaceField = &ToolSchema{
	Type:        SchemaString,
	Description: "Workspace name from the system prompt catalog; repository full/name aliases are accepted, and this may be omitted when exactly one workspace is bound.",
}
