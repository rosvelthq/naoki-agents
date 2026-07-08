package upsert

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Name          string
	URL           string
	Enabled       bool
	IsOrgScoped   bool
	IsAllProjects bool
}
