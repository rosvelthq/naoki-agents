package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	createfrombacklog "naokiagents/service/core/application/usecases/projects/createfrombacklog"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
)

type Handler struct {
	createProject     *createproject.UseCase
	createFromBacklog *createfrombacklog.UseCase
	listProjects      *listprojects.UseCase
	getProject        *getproject.UseCase
	deleteProject     *deleteproject.UseCase
}

func NewHandler(
	createProject *createproject.UseCase,
	createFromBacklog *createfrombacklog.UseCase,
	listProjects *listprojects.UseCase,
	getProject *getproject.UseCase,
	deleteProject *deleteproject.UseCase,
) *Handler {
	return &Handler{
		createProject:     createProject,
		createFromBacklog: createFromBacklog,
		listProjects:      listProjects,
		getProject:        getProject,
		deleteProject:     deleteProject,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}
