package publish

import publishlib "naokiagents/service/core/application/usecases/tickets/execution/publish/library"

func libRoutes(routes []WorkspacePublishRoute) []publishlib.PublishRoute {
	out := make([]publishlib.PublishRoute, len(routes))
	for i, r := range routes {
		out[i] = publishlib.PublishRoute{
			RepositoryID:   r.RepositoryID,
			RepoKey:        r.RepoKey,
			BaseBranch:     r.BaseBranch,
			InstallationID: r.InstallationID,
		}
	}
	return out
}
