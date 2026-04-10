package platform

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
)

// RegisterRoutes sets up all routes on the given mux.
func RegisterRoutes(mux *http.ServeMux, authH *AuthHandler, projectsH *ProjectsHandler, authMw func(http.Handler) http.Handler) {
	// Public routes
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("POST /v1/auth/signup", authH.Signup)
	mux.HandleFunc("POST /v1/auth/login", authH.Login)
	mux.HandleFunc("POST /v1/auth/refresh", authH.Refresh)

	// Protected routes
	protected := http.NewServeMux()
	protected.HandleFunc("POST /v1/auth/logout", authH.Logout)

	// Projects
	protected.HandleFunc("POST /v1/projects", projectsH.CreateProject)
	protected.HandleFunc("POST /v1/projects/list", projectsH.ListProjects)
	protected.HandleFunc("POST /v1/projects/{name}", projectsH.GetProject)
	protected.HandleFunc("POST /v1/projects/{name}/delete", projectsH.DeleteProject)

	// Repositories
	protected.HandleFunc("POST /v1/projects/{name}/repositories", projectsH.AddRepositories)
	protected.HandleFunc("POST /v1/projects/{name}/repositories/list", projectsH.ListRepositories)
	protected.HandleFunc("POST /v1/projects/{name}/repositories/remove", projectsH.RemoveRepositories)

	// Issue trackers
	protected.HandleFunc("POST /v1/projects/{name}/isstrackers", projectsH.AddIssTrackers)
	protected.HandleFunc("POST /v1/projects/{name}/isstrackers/list", projectsH.ListIssTrackers)
	protected.HandleFunc("POST /v1/projects/{name}/isstrackers/remove", projectsH.RemoveIssTrackers)

	// Directives
	protected.HandleFunc("POST /v1/projects/{name}/directives", projectsH.AddDirectives)
	protected.HandleFunc("POST /v1/projects/{name}/directives/list", projectsH.ListDirectives)
	protected.HandleFunc("POST /v1/projects/{name}/directives/remove", projectsH.RemoveDirectives)

	mux.Handle("/v1/", authMw(protected))
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
