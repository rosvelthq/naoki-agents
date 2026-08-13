package projectruntime

import (
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	varsdelete "naokiagents/service/core/application/usecases/projects/resources/variables/delete"
	varslist "naokiagents/service/core/application/usecases/projects/resources/variables/list"
	varsupsert "naokiagents/service/core/application/usecases/projects/resources/variables/upsert"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListVariables(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*varslist.UseCase](scope)
	resp, err := uc.Execute(r.Context(), varslist.Command{
		ProjectID:    r.PathValue("projectId"),
		RepositoryID: r.PathValue("repositoryId"),
	})
	if err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}
	out := make([]VariableDTO, len(resp.Variables))
	for i, v := range resp.Variables {
		out[i] = VariableDTO{
			Name: v.Name, Value: v.Value, Sensitive: v.Sensitive,
			Reference: v.Reference, ValueTarget: v.ValueTarget,
		}
	}
	httputil.WriteJSON(w, http.StatusOK, VariablesResponse{Variables: out})
}

func (h *Handler) UpsertVariable(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc := di.MustGet[*varsupsert.UseCase](scope)
	org := di.MustGet[input.CurrentOrganization](scope)
	var req UpsertVariableRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := uc.Execute(r.Context(), varsupsert.Command{
		ProjectID:      r.PathValue("projectId"),
		OrganizationID: org.ID(),
		RepositoryID:   r.PathValue("repositoryId"),
		Name:           r.PathValue("name"),
		Value:          req.Value,
		Sensitive:      req.Sensitive,
		ValueTarget:    req.ValueTarget,
	})
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, variable.ErrSensitiveOneWay) {
			code = http.StatusConflict
		}
		httputil.WriteError(w, statusFor(err, code), err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, VariableDTO{
		Name: resp.Name, Value: resp.Value, Sensitive: resp.Sensitive,
		Reference: resp.Reference, ValueTarget: resp.ValueTarget,
	})
}

func (h *Handler) DeleteVariable(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	target := r.URL.Query().Get("value_target")
	if target == "" {
		httputil.WriteError(w, http.StatusBadRequest, "value_target is required")
		return
	}
	if _, err := variable.ParseValueTarget(target); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	uc := di.MustGet[*varsdelete.UseCase](scope)
	if _, err := uc.Execute(r.Context(), varsdelete.Command{
		ProjectID:    r.PathValue("projectId"),
		RepositoryID: r.PathValue("repositoryId"),
		Name:         r.PathValue("name"),
		ValueTarget:  target,
	}); err != nil {
		httputil.WriteError(w, statusFor(err, http.StatusInternalServerError), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
