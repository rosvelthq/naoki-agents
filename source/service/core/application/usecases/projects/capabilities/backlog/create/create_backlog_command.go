package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/backlog"
)

type Clarification struct {
	Question string
	Answer   string
}

// PlannedRepository describes one repository that should be initialized inside
// the project when the generated plan calls for a multi-repo product.
type PlannedRepository struct {
	Name         string
	Role         string
	Description  string
	ProductType  string
	TemplateHint string
}

// Command carries the inputs to create a project from a generated backlog.
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID          string
	Name               string
	Description        string
	Backlog            backlog.Backlog
	Clarifications     []Clarification
	DesignStyle        string
	Repositories       []PlannedRepository
	UseDefaultTemplate bool // skip bestTemplateMatch; go straight to productTypeToPackageID
	// MCPServerNames are org MCP server connections the user connected for this
	// product and wants the new project's agent/ticket loop to use. Each is
	// linked to the created project (explicit N:N grant), independent of the
	// server's is_all_projects wildcard. Unknown names are skipped.
	MCPServerNames []string
}
