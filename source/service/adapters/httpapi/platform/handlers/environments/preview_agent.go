package environments

import (
	"context"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/domain/environment"
	"naokiagents/services/previewagent"
)

// The preview agent (services/previewagent) lets the Naoki app pick elements
// and place comment pins inside a previewed web app. The slice owns the script,
// the injection decision and the injector; the proxy owns who gets it: the
// session opt-in (POST /open tools=1, carried signed in the environment session
// token as SessionTokenClaims.PreviewTools), authentication, RBAC and routing
// of previewagent.ScriptPath.
//
// Endpoints carry no kind (web vs desktop/terminal) in the environment model or
// in NAOKIFILE IMAGE.PORTS, so the proxy cannot tell a noVNC or ttyd port from a
// web app. The client opt-in is the only gate: the app asks for tools=1 for web
// previews only.

type previewToolsCtxKey struct{}

func withPreviewTools(ctx context.Context, on bool) context.Context {
	if !on {
		return ctx
	}
	return context.WithValue(ctx, previewToolsCtxKey{}, true)
}

func previewToolsFromCtx(ctx context.Context) bool {
	on, _ := ctx.Value(previewToolsCtxKey{}).(bool)
	return on
}

// serveAgentScript answers previewagent.ScriptPath. It runs behind
// withEnvironmentAuth and applies the same environment:read gate as serve();
// a session without the preview-tools opt-in gets 404, as if the path did not
// exist.
func (p *Proxy) serveAgentScript(w http.ResponseWriter, r *http.Request, row *environment.Environment) {
	acct, ok := authctx.AccountFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r, ok = p.enforceEnvironmentRead(w, r, acct.ID, row); !ok {
		return
	}
	if !previewToolsFromCtx(r.Context()) || p.agent == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	p.agent.ServeScript(w, r)
}

// injectsPreviewAgent decides on the request alone (Rewrite runs before the
// response exists) whether this exchange may carry the agent tag.
func injectsPreviewAgent(r *http.Request) bool {
	return previewagent.RequestQualifies(r, previewToolsFromCtx(r.Context()))
}
