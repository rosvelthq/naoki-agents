package listinstallationrepositories

import "naokiagents/service/core/application/interfaces"

type Repository struct {
	RepoID   int64
	FullName string
	Private  bool
	Admin    bool
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Repositories []Repository
}
