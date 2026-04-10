package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	"naokiagents/service/core/domain/project"
)

func (h *Handler) ListDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req ListDirectivesRequest
	// Body is optional for list
	_ = httputil.DecodeBody(r, &req)

	cmd := listdirectives.Command{
		AccountID:   h.accountID(r),
		ProjectName: name,
	}
	if req.Kind != "" {
		k := project.DirectiveKind(strings.ToUpper(req.Kind))
		cmd.Kind = &k
	}

	resp, err := h.listDirectives.Execute(r.Context(), cmd)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toListDirectivesResponse(resp))
}
