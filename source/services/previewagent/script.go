package previewagent

import (
	_ "embed"
	"net/http"
)

//go:generate go run ./internal/build

// bundle is web/src/agent.ts compiled by internal/bundle. Never edit it by
// hand: change the TypeScript and run go generate.
//
//go:embed dist/agent.min.js
var bundle []byte

// ServeScript answers GET/HEAD ScriptPath with the rendered agent. The caller
// has already decided the request may see it (session, RBAC, opt-in); this
// only enforces the method and sets the response headers.
func (a *Agent) ServeScript(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/javascript; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(a.script)
	}
}
