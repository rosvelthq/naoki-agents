package platform

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

// RegisterRoutes sets up all routes on the given mux.
func RegisterRoutes(mux *http.ServeMux, authH *AuthHandler, projectsH *ProjectsHandler, ticketsH *TicketsHandler, authMw, orgMw func(http.Handler) http.Handler) {
	// Public routes
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("POST /v1/auth/signup", authH.Signup)
	mux.HandleFunc("POST /v1/auth/login", authH.Login)
	mux.HandleFunc("POST /v1/auth/refresh", authH.Refresh)

	// Protected routes
	protected := http.NewServeMux()
	protected.HandleFunc("POST /v1/auth/logout", authH.Logout)

	// Org-scoped routes (projects, trackers, tickets, threads)
	orgProtected := http.NewServeMux()

	// Projects
	orgProtected.HandleFunc("POST /v1/projects", projectsH.CreateProject)
	orgProtected.HandleFunc("GET /v1/projects", projectsH.ListProjects)
	orgProtected.HandleFunc("GET /v1/projects/{projectId}", projectsH.GetProject)
	orgProtected.HandleFunc("DELETE /v1/projects/{projectId}", projectsH.DeleteProject)

	// Repositories
	orgProtected.HandleFunc("POST /v1/projects/{projectId}/repositories", projectsH.AddRepositories)
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/repositories", projectsH.ListRepositories)
	orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/repositories", projectsH.RemoveRepositories)

	// Directives
	orgProtected.HandleFunc("POST /v1/projects/{projectId}/directives", projectsH.AddDirectives)
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/directives", projectsH.ListDirectives)
	orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/directives/{directiveId}", projectsH.RemoveDirective)

	// Ticket trackers
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/ticket-trackers", ticketsH.ListTrackers)
	orgProtected.HandleFunc("GET /v1/ticket-trackers/{ticketTrackerId}", ticketsH.GetTracker)
	orgProtected.HandleFunc("DELETE /v1/ticket-trackers/{ticketTrackerId}", ticketsH.DeleteTracker)

	// Tickets (scoped under tracker)
	orgProtected.HandleFunc("POST /v1/ticket-trackers/{ticketTrackerId}/tickets", ticketsH.CreateTicket)
	orgProtected.HandleFunc("GET /v1/ticket-trackers/{ticketTrackerId}/tickets", ticketsH.ListTickets)

	// Tickets (flat)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}", ticketsH.GetTicket)
	orgProtected.HandleFunc("PATCH /v1/tickets/{ticketId}", ticketsH.UpdateTicket)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}", ticketsH.DeleteTicket)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/transition", ticketsH.TransitionTicket)

	// Labels
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/labels", ticketsH.AddLabel)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/labels", ticketsH.ListLabels)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/labels", ticketsH.RemoveLabel)

	// Relations
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/relations", ticketsH.AddRelation)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/relations", ticketsH.ListRelations)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/relations/{relationId}", ticketsH.RemoveRelation)

	// Threads
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/threads", ticketsH.CreateThread)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/threads", ticketsH.ListThreads)

	// Messages
	orgProtected.HandleFunc("POST /v1/threads/{threadId}/messages", ticketsH.CreateMessage)
	orgProtected.HandleFunc("GET /v1/threads/{threadId}/messages", ticketsH.ListMessages)

	protected.Handle("/v1/projects/", orgMw(orgProtected))
	protected.Handle("/v1/projects", orgMw(orgProtected))
	protected.Handle("/v1/ticket-trackers/", orgMw(orgProtected))
	protected.Handle("/v1/tickets/", orgMw(orgProtected))
	protected.Handle("/v1/threads/", orgMw(orgProtected))

	mux.Handle("/v1/", authMw(protected))
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
