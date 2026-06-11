package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	createfrombacklog "naokiagents/service/core/application/usecases/projects/createfrombacklog"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
)

type Handler struct {
	createProject    *createproject.UseCase
	createFromBacklog *createfrombacklog.UseCase
	listProjects     *listprojects.UseCase
	getProject       *getproject.UseCase
	deleteProject    *deleteproject.UseCase
	addDirectives    *adddirectives.UseCase
	listDirectives   *listdirectives.UseCase
	removeDirectives *removedirectives.UseCase
}

func NewHandler(
	createProject *createproject.UseCase,
	createFromBacklog *createfrombacklog.UseCase,
	listProjects *listprojects.UseCase,
	getProject *getproject.UseCase,
	deleteProject *deleteproject.UseCase,
	addDirectives *adddirectives.UseCase,
	listDirectives *listdirectives.UseCase,
	removeDirectives *removedirectives.UseCase,
) *Handler {
	return &Handler{
		createProject:    createProject,
		createFromBacklog: createFromBacklog,
		listProjects:     listProjects,
		getProject:       getProject,
		deleteProject:    deleteProject,
		addDirectives:    addDirectives,
		listDirectives:   listDirectives,
		removeDirectives: removeDirectives,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}

// parseDirectiveRef parses "kind:name" format.
func parseDirectiveRef(ref string) (kind, name string) {
	parts := strings.SplitN(ref, ":", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return ref, ""
}
