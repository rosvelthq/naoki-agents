package platform

import (
	"net/http"

	"naokiagents/adapters/httpapi/platform/handlers/activity"
	"naokiagents/adapters/httpapi/platform/handlers/comments"
	"naokiagents/adapters/httpapi/platform/handlers/health"
	"naokiagents/adapters/httpapi/platform/handlers/issues"
	"naokiagents/adapters/httpapi/platform/handlers/projects"
	"naokiagents/adapters/httpapi/platform/internal/middleware"
	"naokiagents/core/ports/output"
)

// RegisterRoutes wires every route on mux using the provided sub-handlers.
// All /v1/ routes are protected by the auth middleware.
func RegisterRoutes(mux *http.ServeMux, auth output.AuthProvider, ph *projects.Handler, ih *issues.Handler, ch *comments.Handler, ah *activity.Handler) {
	// Public
	mux.HandleFunc("GET /healthz", health.Handler)

	// Protected — all /v1/ routes go through auth.
	v1 := http.NewServeMux()

	// Projects
	v1.HandleFunc("GET /v1/projects", ph.List)
	v1.HandleFunc("POST /v1/projects", ph.Create)
	v1.HandleFunc("GET /v1/projects/{name}", ph.Show)
	v1.HandleFunc("DELETE /v1/projects/{name}", ph.Delete)

	// Stylesheets
	v1.HandleFunc("GET /v1/projects/{name}/stylesheets", ph.Stylesheets)

	// Run script
	v1.HandleFunc("POST /v1/projects/{name}/run", ph.RunScript)

	// Admin
	v1.HandleFunc("POST /v1/admin/clean", ph.CleanDatabases)

	// Files
	v1.HandleFunc("GET /v1/projects/{name}/tree", ph.FileTree)
	v1.HandleFunc("GET /v1/projects/{name}/blob/{path...}", ph.FileContent)

	// Repositories
	v1.HandleFunc("GET /v1/projects/{name}/repositories", ph.ListRepositories)
	v1.HandleFunc("POST /v1/projects/{name}/repositories", ph.AddRepositories)
	v1.HandleFunc("DELETE /v1/projects/{name}/repositories", ph.RemoveRepositories)

	// Issue trackers
	v1.HandleFunc("POST /v1/projects/{name}/isstrackers/toggle", ph.ToggleIsstracker)
	v1.HandleFunc("GET /v1/projects/{name}/isstrackers", ph.ListIsstrackers)
	v1.HandleFunc("POST /v1/projects/{name}/isstrackers", ph.AddIsstrackers)
	v1.HandleFunc("DELETE /v1/projects/{name}/isstrackers", ph.RemoveIsstrackers)

	// Directives
	v1.HandleFunc("GET /v1/projects/{name}/directives", ph.ListDirectives)
	v1.HandleFunc("POST /v1/projects/{name}/directives", ph.AddDirectives)
	v1.HandleFunc("DELETE /v1/projects/{name}/directives", ph.RemoveDirectives)

	// Issues
	v1.HandleFunc("GET /v1/projects/{id}/issues", ih.List)
	v1.HandleFunc("POST /v1/projects/{id}/issues", ih.Create)
	v1.HandleFunc("GET /v1/projects/{id}/issues/next", ih.Next)
	v1.HandleFunc("GET /v1/projects/{id}/issues/{issueId}", ih.Get)
	v1.HandleFunc("PATCH /v1/projects/{id}/issues/{issueId}", ih.Update)
	v1.HandleFunc("DELETE /v1/projects/{id}/issues/{issueId}", ih.Delete)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}/transition", ih.Transition)

	// Comments
	v1.HandleFunc("GET /v1/projects/{id}/issues/{issueId}/comments", ch.List)
	v1.HandleFunc("POST /v1/projects/{id}/issues/{issueId}/comments", ch.Add)
	v1.HandleFunc("GET /v1/projects/{id}/issues/{issueId}/comments/{commentId}", ch.Get)
	v1.HandleFunc("GET /v1/projects/{id}/issues/{issueId}/comments/{commentId}/replies", ch.Replies)

	// Activity
	v1.HandleFunc("GET /v1/projects/{id}/activity", ah.ListByProject)

	mux.Handle("/v1/", middleware.Auth(auth)(v1))
}
