package platform

import (
	"net/http"

	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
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
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	removeisstrackers "naokiagents/service/core/application/usecases/projects/trackers/remove"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
	"naokiagents/service/core/ports/output"
)

type AuthHandler = authpkg.Handler
type ProjectsHandler = projectspkg.Handler

func NewAuthHandler(auth output.AuthProvider, register *registeraccount.UseCase) *AuthHandler {
	return authpkg.NewHandler(auth, register)
}

func NewProjectsHandler(
	cp *createproject.UseCase,
	lp *listprojects.UseCase,
	gp *getproject.UseCase,
	dp *deleteproject.UseCase,
	ar *addrepositories.UseCase,
	lr *listrepositories.UseCase,
	rr *removerepositories.UseCase,
	at *addisstrackers.UseCase,
	lt *listisstrackers.UseCase,
	rt *removeisstrackers.UseCase,
	ad *adddirectives.UseCase,
	ld *listdirectives.UseCase,
	rd *removedirectives.UseCase,
) *ProjectsHandler {
	return projectspkg.NewHandler(cp, lp, gp, dp, ar, lr, rr, at, lt, rt, ad, ld, rd)
}

func AuthMiddleware(provider output.AuthProvider) func(http.Handler) http.Handler {
	return middleware.Auth(provider)
}
