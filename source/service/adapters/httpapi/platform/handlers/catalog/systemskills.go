package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/core/application/library/systemskill"
)

// ListSystemSkills exposes the built-in skills.
//
// They are read-only and identical for every organization: they ship with the
// product, and their content is Go code. Listing them exists so what an agent
// is told is inspectable rather than folklore — an operator comparing agent
// behaviour against org skills was previously missing half the prompt.
func (h *Handler) ListSystemSkills(w http.ResponseWriter, _ *http.Request) {
	all := systemskill.All()
	items := make([]SystemSkillDTO, 0, len(all))
	for _, s := range all {
		items = append(items, SystemSkillDTO{
			Slug:        s.Slug,
			Name:        s.Name,
			Description: s.Description,
			Tools:       s.Tools,
			JobKinds:    s.JobKinds,
			Content:     systemskill.Preview(s),
		})
	}
	httputil.WriteJSON(w, http.StatusOK, ListSystemSkillsResponse{SystemSkills: items})
}
