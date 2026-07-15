package upsert

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	RepositoryID string
	Name         string
	ValueTarget  string
	Value        string
	Sensitive    bool
}
