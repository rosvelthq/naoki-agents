package projects

import (
	"net/http"
	"strings"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	"naokiagents/service/core/domain/project"
)

func (h *Handler) AddDirectives(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req AddDirectivesRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	refs := make([]adddirectives.DirectiveRef, len(req.Directives))
	for i, d := range req.Directives {
		kind, dname := parseDirectiveRef(d.Ref)
		refs[i] = adddirectives.DirectiveRef{
			Kind:    project.DirectiveKind(strings.ToUpper(kind)),
			Name:    dname,
			Content: d.Content,
		}
	}

	resp, err := h.addDirectives.Execute(r.Context(), adddirectives.Command{
		AccountID:   h.accountID(r),
		ProjectName: name,
		Directives:  refs,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toDirectivesResponse(resp))
}
