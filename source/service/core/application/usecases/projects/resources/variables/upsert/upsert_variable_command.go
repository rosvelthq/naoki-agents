package upsert

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID        string
	OrganizationID   string
	RepositoryID     string
	Name             string
	Value            string
	Sensitive        bool
	ValueTarget      string
	ReplaceSensitive bool
}
