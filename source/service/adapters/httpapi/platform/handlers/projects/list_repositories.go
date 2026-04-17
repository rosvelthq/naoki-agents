package projects

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
)

func (h *Handler) ListRepositories(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("projectId")
	offset, limit := httputil.PaginationFromRequest(r)

	resp, err := h.listRepos.Execute(r.Context(), listrepositories.Command{
		OrganizationID: h.organizationID(r),
		ProjectID:      projectID,
		Offset:         offset,
		Limit:          limit,
	})
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, err.Error())
		return
	}

	items := make([]RepoDTOOut, len(resp.Repositories))
	for i, rr := range resp.Repositories {
		items[i] = RepoDTOOut{ID: rr.ID, LocalPath: rr.LocalPath, Remote: rr.Remote, BaseBranch: rr.BaseBranch}
	}
	httputil.WriteJSON(w, http.StatusOK, httputil.Chunk[RepoDTOOut]{
		Offset: offset,
		Limit:  limit,
		Total:  resp.Total,
		Items:  items,
	})
}
