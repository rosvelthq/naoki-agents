package tickets

import (
	"errors"
	"fmt"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/resources/labels/remove"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/resources/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/resources/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/core/ports/output"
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
	ticketMove ticketmove.TicketMoveService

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

	// Events
	listEvents *listevents.UseCase

	// Permission
	enforcer output.PermissionEnforcer
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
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
	ticketMove ticketmove.TicketMoveService,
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
	le *listevents.UseCase,
	enf output.PermissionEnforcer,
	trackerRepo output.TicketTrackerRepository,
	ticketRepo output.TicketRepository,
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
		ticketMove: ticketMove,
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
		listEvents:       le,
		enforcer:         enf,
		trackers:         trackerRepo,
		tickets:          ticketRepo,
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

func (h *Handler) projectIDByTracker(r *http.Request, trackerID string) (string, error) {
	t, err := h.trackers.GetByID(r.Context(), trackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("tracker not found: %s", trackerID)
	}
	return t.ProjectID, nil
}

func (h *Handler) projectIDByTicket(r *http.Request, ticketID string) (string, error) {
	t, err := h.tickets.GetByID(r.Context(), ticketID)
	if err != nil {
		return "", fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return "", fmt.Errorf("ticket not found: %s", ticketID)
	}
	return h.projectIDByTracker(r, t.TicketTrackerID)
}

func (h *Handler) forbid(w http.ResponseWriter, r *http.Request, projectID, resource, action string) bool {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		httputil.WriteError(w, http.StatusUnauthorized, "missing account context")
		return true
	}
	if err := h.enforcer.CanInProject(r.Context(), acct.ID, projectID, resource, action); err != nil {
		if errors.Is(err, output.ErrForbidden) {
			httputil.WriteError(w, http.StatusForbidden, "forbidden")
		} else {
			log.Printf("permission check error: %v", err)
			httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
		}
		return true
	}
	return false
}
