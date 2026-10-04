package threadsv2

import (
	"errors"
	"log"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	domchat "naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/conversations"
)

// authorize loads the thread of the request and applies exactly the read
// permissions of the old route for its type. It writes the error response
// and returns false when the caller may not read the thread.
//
//   - ASSISTANT: chat:use in the organization and being the owner, through the
//     same use case GET /v1/assistant/threads/{id} runs (non-owner → 404).
//   - CHAT: session:use in the organization and a ticket that resolves in it,
//     as GET /v1/sessions/{ticketId} does.
//   - DISCUSSION, SYSTEM: tickets:read in the project of the thread's ticket,
//     as GET /v1/threads/{id}/messages does.
//
// A thread of another organization is not found: the service is asked with
// the caller's organization.
func (h *Handler) authorize(w http.ResponseWriter, r *http.Request) (conversations.Thread, bool) {
	return h.authorizeFor(w, r, "read")
}

func (h *Handler) authorizeWrite(w http.ResponseWriter, r *http.Request) (conversations.Thread, bool) {
	return h.authorizeFor(w, r, "update")
}

func (h *Handler) authorizeFor(w http.ResponseWriter, r *http.Request, ticketAction string) (conversations.Thread, bool) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok || acct == nil || acct.ID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "auth required")
		return conversations.Thread{}, false
	}
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return conversations.Thread{}, false
	}
	org, err := di.Get[input.CurrentOrganization](scope)
	if err != nil || org.ID() == "" {
		requestscope.WriteMissingScope(w)
		return conversations.Thread{}, false
	}
	enforcer, err := di.Get[output.PermissionEnforcer](scope)
	if err != nil {
		internalError(w, "resolve permission enforcer", err)
		return conversations.Thread{}, false
	}

	threadID := r.PathValue("threadId")
	if !isUUID(threadID) {
		threadNotFound(w)
		return conversations.Thread{}, false
	}
	thread, err := h.conv.GetThread(r.Context(), conversations.GetThread{OrganizationID: org.ID(), ThreadID: threadID})
	if errors.Is(err, conversations.ErrNotFound) || errors.Is(err, conversations.ErrInvalid) {
		threadNotFound(w)
		return conversations.Thread{}, false
	}
	if err != nil {
		internalError(w, "get thread", err)
		return conversations.Thread{}, false
	}

	switch thread.Type {
	case conversations.ThreadAssistant:
		if !allowed(w, enforcer.Can(r.Context(), acct.ID, org.ID(), "chat", "use")) {
			return conversations.Thread{}, false
		}
		// The chat surface registers this use case only when chat is enabled;
		// without it the old route does not exist either.
		uc, err := di.Get[*getconversation.UseCase](scope)
		if err != nil {
			threadNotFound(w)
			return conversations.Thread{}, false
		}
		_, err = uc.Execute(r.Context(), getconversation.Command{AccountID: acct.ID, ConversationID: thread.ID})
		if errors.Is(err, domchat.ErrNotFound) {
			threadNotFound(w)
			return conversations.Thread{}, false
		}
		if err != nil {
			internalError(w, "check assistant thread owner", err)
			return conversations.Thread{}, false
		}
	case conversations.ThreadChat:
		if !allowed(w, enforcer.Can(r.Context(), acct.ID, org.ID(), "session", "use")) {
			return conversations.Thread{}, false
		}
		// GET /v1/sessions/{ticketId} gates on nothing else than the ticket
		// resolving in the organization (reading never checks membership). Its
		// use case also provisions a missing session and refuses closed ones;
		// neither is a permission, and a read must not write.
		if _, ok := ticketProject(r, scope, thread.TicketID); !ok {
			threadNotFound(w)
			return conversations.Thread{}, false
		}
	case conversations.ThreadDiscussion:
		projectID, ok := ticketProject(r, scope, thread.TicketID)
		if !ok {
			threadNotFound(w)
			return conversations.Thread{}, false
		}
		if !allowed(w, enforcer.CanInProject(r.Context(), acct.ID, projectID, "tickets", ticketAction)) {
			return conversations.Thread{}, false
		}
		if ticketAction == "update" && !allowed(w, enforcer.Can(r.Context(), acct.ID, org.ID(), "agentic", "use")) {
			return conversations.Thread{}, false
		}
	case conversations.ThreadSystem:
		projectID, ok := ticketProject(r, scope, thread.TicketID)
		if !ok {
			threadNotFound(w)
			return conversations.Thread{}, false
		}
		if !allowed(w, enforcer.CanInProject(r.Context(), acct.ID, projectID, "tickets", ticketAction)) {
			return conversations.Thread{}, false
		}
	default:
		threadNotFound(w)
		return conversations.Thread{}, false
	}
	return thread, true
}

// ticketProject resolves a thread's ticket to its project the way the old
// ticket routes do (ticket → tracker → project). Any failure is "not found",
// as there.
func ticketProject(r *http.Request, scope *di.Scope, ticketID *string) (string, bool) {
	if ticketID == nil || *ticketID == "" {
		return "", false
	}
	tickets, err := di.Get[output.TicketRepository](scope)
	if err != nil {
		return "", false
	}
	t, err := tickets.GetByID(r.Context(), *ticketID)
	if err != nil || t == nil {
		return "", false
	}
	trackers, err := di.Get[output.TicketTrackerRepository](scope)
	if err != nil {
		return "", false
	}
	tracker, err := trackers.GetByID(r.Context(), t.TicketTrackerID)
	if err != nil || tracker == nil {
		return "", false
	}
	return tracker.ProjectID, true
}

// allowed maps a permission check to the response of the old middleware.
func allowed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return true
	}
	if errors.Is(err, output.ErrForbidden) {
		httputil.WriteError(w, http.StatusForbidden, "forbidden")
		return false
	}
	internalError(w, "permission check", err)
	return false
}

func threadNotFound(w http.ResponseWriter) {
	httputil.WriteError(w, http.StatusNotFound, "thread not found")
}

func internalError(w http.ResponseWriter, op string, err error) {
	log.Printf("v2 threads: %s: %v", op, err)
	httputil.WriteError(w, http.StatusInternalServerError, "internal server error")
}

// isUUID keeps a malformed id from reaching the database as a cast error: it
// is simply a thread that does not exist.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}
