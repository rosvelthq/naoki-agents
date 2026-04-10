package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	addisstrackers "naokiagents/service/core/application/usecases/projects/trackers/add"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	removeisstrackers "naokiagents/service/core/application/usecases/projects/trackers/remove"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
)

type Handler struct {
	createProject    *createproject.UseCase
	listProjects     *listprojects.UseCase
	getProject       *getproject.UseCase
	deleteProject    *deleteproject.UseCase
	addRepos         *addrepositories.UseCase
	listRepos        *listrepositories.UseCase
	removeRepos      *removerepositories.UseCase
	addTrackers      *addisstrackers.UseCase
	listTrackers     *listisstrackers.UseCase
	removeTrackers   *removeisstrackers.UseCase
	addDirectives    *adddirectives.UseCase
	listDirectives   *listdirectives.UseCase
	removeDirectives *removedirectives.UseCase
}

func NewHandler(
	createProject *createproject.UseCase,
	listProjects *listprojects.UseCase,
	getProject *getproject.UseCase,
	deleteProject *deleteproject.UseCase,
	addRepos *addrepositories.UseCase,
	listRepos *listrepositories.UseCase,
	removeRepos *removerepositories.UseCase,
	addTrackers *addisstrackers.UseCase,
	listTrackers *listisstrackers.UseCase,
	removeTrackers *removeisstrackers.UseCase,
	addDirectives *adddirectives.UseCase,
	listDirectives *listdirectives.UseCase,
	removeDirectives *removedirectives.UseCase,
) *Handler {
	return &Handler{
		createProject:    createProject,
		listProjects:     listProjects,
		getProject:       getProject,
		deleteProject:    deleteProject,
		addRepos:         addRepos,
		listRepos:        listRepos,
		removeRepos:      removeRepos,
		addTrackers:      addTrackers,
		listTrackers:     listTrackers,
		removeTrackers:   removeTrackers,
		addDirectives:    addDirectives,
		listDirectives:   listDirectives,
		removeDirectives: removeDirectives,
	}
}

func (h *Handler) accountID(r *http.Request) string {
	acct, _ := authctx.AccountFromContext(r.Context())
	return acct.ID
}

// parseRepositoryRef parses a repository reference.
// SSH/HTTPS URLs are treated as remote, everything else as local path.
func parseRepositoryRef(ref string) (localPath, remote string) {
	if strings.HasPrefix(ref, "git@") || strings.HasPrefix(ref, "https://") {
		return "", ref
	}
	return ref, ""
}

// parseIsstrackerRef parses "adapter@dashboardId" format.
func parseIsstrackerRef(ref string) (adapter, dashboardID string) {
	parts := strings.SplitN(ref, "@", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return ref, ""
}

// parseDirectiveRef parses "kind:name" format.
func parseDirectiveRef(ref string) (kind, name string) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return ref, ""
}
