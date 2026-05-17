package initialize

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
)

var (
	ErrProjectNotFound     = errors.New("project not found in this organization")
	ErrTemplateNotFound    = errors.New("template not found")
	ErrInstallationUnknown = errors.New("installation not found")
)

// Command carries the inputs for asynchronous repository initialization.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID         string
	OrganizationID string
	ProjectID      string
	InstallationID string
	TemplateID     string
	Name           string
	Description    string
	Private        bool
}
