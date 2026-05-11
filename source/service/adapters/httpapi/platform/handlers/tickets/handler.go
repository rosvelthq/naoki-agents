package tickets

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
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
	transitionticket "naokiagents/service/core/application/services/tickets"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/trackers/list"
)

type Handler struct {
	// Trackers
	listTrackers  *listtrackers.UseCase
	getTracker    *gettracker.UseCase
	deleteTracker *deletetracker.UseCase

	// Tickets
	createTicket     *createticket.UseCase
	getTicket        *getticket.UseCase
	listTickets      *listtickets.UseCase
	updateTicket     *updateticket.UseCase
	deleteTicket     *deleteticket.UseCase
	transitionTicket transitionticket.Service

	// Labels
	addLabel    *addlabel.UseCase
	removeLabel *removelabel.UseCase
	listLabels  *listlabels.UseCase

	// Relations
	addRelation    *addrelation.UseCase
	removeRelation *removerelation.UseCase
	listRelations  *listrelations.UseCase

	// Threads
	createThread *createthread.UseCase
	listThreads  *listthreads.UseCase

	// Messages
	createMessage *createmessage.UseCase
	listMessages  *listmessages.UseCase
}

func NewHandler(
	lt *listtrackers.UseCase,
	gt *gettracker.UseCase,
	dt *deletetracker.UseCase,
	ct *createticket.UseCase,
	getT *getticket.UseCase,
	listT *listtickets.UseCase,
	updT *updateticket.UseCase,
	delT *deleteticket.UseCase,
	transT transitionticket.Service,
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
) *Handler {
	return &Handler{
		listTrackers:     lt,
		getTracker:       gt,
		deleteTracker:    dt,
		createTicket:     ct,
		getTicket:        getT,
		listTickets:      listT,
		updateTicket:     updT,
		deleteTicket:     delT,
		transitionTicket: transT,
		addLabel:         al,
		removeLabel:      rl,
		listLabels:       ll,
		addRelation:      ar,
		removeRelation:   rr,
		listRelations:    lr,
		createThread:     cth,
		listThreads:      lth,
		createMessage:    cm,
		listMessages:     lm,
	}
}

func (h *Handler) accountID(r *http.Request) string {
	acct, _ := authctx.AccountFromContext(r.Context())
	return acct.ID
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}
