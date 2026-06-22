package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
)

type Handler struct {
	createProject     *createproject.UseCase
	createFromBacklog *createbacklog.UseCase
	listProjects      *listprojects.UseCase
	getProject        *getproject.UseCase
	updateProject     *updateproject.UseCase
	deleteProject     *deleteproject.UseCase
}

func NewHandler(
	createProject *createproject.UseCase,
	createFromBacklog *createbacklog.UseCase,
	listProjects *listprojects.UseCase,
	getProject *getproject.UseCase,
	updateProject *updateproject.UseCase,
	deleteProject *deleteproject.UseCase,
) *Handler {
	return &Handler{
		createProject:     createProject,
		createFromBacklog: createFromBacklog,
		listProjects:      listProjects,
		getProject:        getProject,
		updateProject:     updateProject,
		deleteProject:     deleteProject,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}
