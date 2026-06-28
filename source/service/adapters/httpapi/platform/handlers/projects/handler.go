package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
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
	listActiveJobs    *listactivejobs.UseCase
}

func NewHandler(
	createProject *createproject.UseCase,
	createFromBacklog *createbacklog.UseCase,
	listProjects *listprojects.UseCase,
	getProject *getproject.UseCase,
	updateProject *updateproject.UseCase,
	deleteProject *deleteproject.UseCase,
	listActiveJobs *listactivejobs.UseCase,
) *Handler {
	return &Handler{
		createProject:     createProject,
		createFromBacklog: createFromBacklog,
		listProjects:      listProjects,
		getProject:        getProject,
		updateProject:     updateProject,
		deleteProject:     deleteProject,
		listActiveJobs:    listActiveJobs,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}
