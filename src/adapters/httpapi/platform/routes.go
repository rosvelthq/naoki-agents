package platform

import (
	"net/http"

	"naokiagents/adapters/httpapi/platform/handlers/health"
	"naokiagents/adapters/httpapi/platform/handlers/issues"
	"naokiagents/adapters/httpapi/platform/handlers/projects"
	"naokiagents/adapters/httpapi/platform/internal/middleware"
	"naokiagents/core/ports/output"
)

// RegisterRoutes wires every route on mux using the provided sub-handlers.
// All /v1/ routes are protected by the auth middleware.
func RegisterRoutes(mux *http.ServeMux, auth output.AuthProvider, ph *projects.Handler, ih *issues.Handler) {
	// Public
	mux.HandleFunc("GET /healthz", health.Handler)

	// Protected — all /v1/ routes go through auth.
	v1 := http.NewServeMux()

	// Projects
	v1.HandleFunc("POST /v1/projects", ph.Create)
	v1.HandleFunc("POST /v1/projects/{name}", ph.Show)
	v1.HandleFunc("DELETE /v1/projects/{name}", ph.Delete)

	// Repositories
	v1.HandleFunc("POST /v1/projects/{name}/repositories", ph.AddRepositories)
	v1.HandleFunc("POST /v1/projects/{name}/repositories/remove", ph.RemoveRepositories)

	// Issue trackers
	v1.HandleFunc("POST /v1/projects/{name}/isstrackers", ph.AddIsstrackers)
	v1.HandleFunc("POST /v1/projects/{name}/isstrackers/remove", ph.RemoveIsstrackers)

	// Directives
	v1.HandleFunc("POST /v1/projects/{name}/directives", ph.AddDirectives)
	v1.HandleFunc("POST /v1/projects/{name}/directives/list", ph.ListDirectives)
	v1.HandleFunc("POST /v1/projects/{name}/directives/remove", ph.RemoveDirectives)

	// Issues (scoped under projects)
	v1.HandleFunc("POST /v1/projects/{id}/issues", ih.Create)
	v1.HandleFunc("POST /v1/projects/{id}/issues/list", ih.List)
	v1.HandleFunc("POST /v1/projects/{id}/issues/next", ih.Next)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}", ih.Get)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}/update", ih.Update)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}/transition", ih.Transition)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}/delete", ih.Delete)

	mux.Handle("/v1/", middleware.Auth(auth)(v1))
}
