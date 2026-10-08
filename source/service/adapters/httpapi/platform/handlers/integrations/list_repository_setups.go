package integrations

import (
	"errors"
	"net/http"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	listsetups "naokiagents/service/core/application/usecases/vcs/resources/setups/list"
	"naokiagents/service/infrastructure/di"
)

// RepositorySetupDTO is one repository being created from a template, with
// the stage it stands at end to end (job, then evaluation and image build).
type RepositorySetupDTO struct {
	ID             string  `json:"id"`
	TemplateID     string  `json:"template_id"`
	RepositoryName string  `json:"repository_name"`
	RepoFullName   *string `json:"repo_full_name,omitempty"`
	LinkID         *string `json:"link_id,omitempty"`
	Stage          string  `json:"stage"`
	Error          *string `json:"error,omitempty"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type ListRepositorySetupsResponse struct {
	Setups []RepositorySetupDTO `json:"setups"`
}

// ListRepositorySetups returns the project's latest repositories created from
// templates, newest first.
func (h *Handler) ListRepositorySetups(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}
	uc, err := di.Get[*listsetups.UseCase](scope)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, "repository setups are not available")
		return
	}
	projectID := r.PathValue("projectId")
	if projectID == "" {
		httputil.WriteError(w, http.StatusBadRequest, "project id is required")
		return
	}

	resp, err := uc.Execute(r.Context(), listsetups.Command{ProjectID: projectID})
	if err != nil {
		if errors.Is(err, listsetups.ErrProjectNotFound) {
			httputil.WriteError(w, http.StatusNotFound, err.Error())
			return
		}
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := ListRepositorySetupsResponse{Setups: make([]RepositorySetupDTO, 0, len(resp.Setups))}
	for _, s := range resp.Setups {
		out.Setups = append(out.Setups, RepositorySetupDTO{
			ID:             s.ID,
			TemplateID:     s.TemplateID,
			RepositoryName: s.RepositoryName,
			RepoFullName:   optional(s.RepoFullName),
			LinkID:         optional(s.LinkID),
			Stage:          string(s.Stage),
			Error:          optional(s.Error),
			CreatedAt:      s.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:      s.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
