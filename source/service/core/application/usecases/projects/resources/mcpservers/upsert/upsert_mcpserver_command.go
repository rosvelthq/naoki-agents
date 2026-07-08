package upsert

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	Name          string
	URL           string
	Description   string
	Enabled       bool
	IsOrgScoped   bool
	IsAllProjects bool
	// Headers maps header key → cleartext value. Values are encrypted at
	// rest by the repository (pgcrypto); nothing is echoed back.
	Headers map[string]string
}
