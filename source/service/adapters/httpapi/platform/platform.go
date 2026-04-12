package platform

import (
	"net/http"

	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
	createticket "naokiagents/service/core/application/usecases/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/get"
	addlabel "naokiagents/service/core/application/usecases/tickets/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/labels/remove"
	listtickets "naokiagents/service/core/application/usecases/tickets/list"
	createmessage "naokiagents/service/core/application/usecases/tickets/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/messages/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/threads/list"
	transitionticket "naokiagents/service/core/application/usecases/tickets/transition"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/trackers/list"
	"naokiagents/service/core/ports/output"
)

type AuthHandler = authpkg.Handler
type ProjectsHandler = projectspkg.Handler
type TicketsHandler = ticketspkg.Handler

func NewAuthHandler(auth output.AuthProvider, register *registeraccount.UseCase, login *loginaccount.UseCase) *AuthHandler {
	return authpkg.NewHandler(auth, register, login)
}

func NewProjectsHandler(
	cp *createproject.UseCase,
	lp *listprojects.UseCase,
	gp *getproject.UseCase,
	dp *deleteproject.UseCase,
	ar *addrepositories.UseCase,
	lr *listrepositories.UseCase,
	rr *removerepositories.UseCase,
	ad *adddirectives.UseCase,
	ld *listdirectives.UseCase,
	rd *removedirectives.UseCase,
) *ProjectsHandler {
	return projectspkg.NewHandler(cp, lp, gp, dp, ar, lr, rr, ad, ld, rd)
}

func NewTicketsHandler(
	lt *listtrackers.UseCase,
	gt *gettracker.UseCase,
	dt *deletetracker.UseCase,
	ct *createticket.UseCase,
	getT *getticket.UseCase,
	listT *listtickets.UseCase,
	updT *updateticket.UseCase,
	delT *deleteticket.UseCase,
	transT *transitionticket.UseCase,
	al *addlabel.UseCase,
	rl *removelabel.UseCase,
	ll *listlabels.UseCase,
	ar *addrelation.UseCase,
	rr *removerelation.UseCase,
	lr *listrelations.UseCase,
	cth *createthread.UseCase,
	lth *listthreads.UseCase,
	cm *createmessage.UseCase,
	lm *listmessages.UseCase,
) *TicketsHandler {
	return ticketspkg.NewHandler(lt, gt, dt, ct, getT, listT, updT, delT, transT, al, rl, ll, ar, rr, lr, cth, lth, cm, lm)
}

func AuthMiddleware(provider output.AuthProvider) func(http.Handler) http.Handler {
	return middleware.Auth(provider)
}

func OrganizationMiddleware(orgs output.OrganizationRepository) func(http.Handler) http.Handler {
	return middleware.Organization(orgs)
}
