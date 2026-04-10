package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	"naokiagents/service/core/domain/project"
)

func (h *Handler) RemoveDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req RemoveDirectivesRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	for _, d := range req.Directives {
		kind, dname := parseDirectiveRef(d.Ref)
		_, err := h.removeDirectives.Execute(r.Context(), removedirectives.Command{
			AccountID:   h.accountID(r),
			ProjectName: name,
			Kind:        project.DirectiveKind(strings.ToUpper(kind)),
			Name:        dname,
		})
		if err != nil {
			httputil.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	w.WriteHeader(http.StatusNoContent)
}
