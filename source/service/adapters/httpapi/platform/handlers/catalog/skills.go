package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
)

func (h *Handler) ListSkills(w http.ResponseWriter, r *http.Request) {
	resp, err := h.listSkills.Execute(r.Context(), listskills.Command{OrganizationID: h.organizationID(r)})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list skills")
		return
	}
	items := make([]SkillDTO, len(resp.Skills))
	for i, s := range resp.Skills {
		items[i] = toSkillDTO(s)
	}
	httputil.WriteJSON(w, http.StatusOK, ListSkillsResponse{Skills: items})
}

func (h *Handler) GetSkill(w http.ResponseWriter, r *http.Request) {
	resp, err := h.getSkill.Execute(r.Context(), getskill.Command{
		OrganizationID: h.organizationID(r),
		SkillID:        r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get skill")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toSkillDTO(resp.Skill))
}

func (h *Handler) CreateSkill(w http.ResponseWriter, r *http.Request) {
	var req CreateSkillRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := h.createSkill.Execute(r.Context(), createskill.Command{
		OrganizationID: h.organizationID(r),
		Name:           req.Name,
		Description:    req.Description,
		Content:        req.Content,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create skill")
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, toSkillDTO(resp.Skill))
}

func (h *Handler) UpdateSkill(w http.ResponseWriter, r *http.Request) {
	var req UpdateSkillRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	resp, err := h.updateSkill.Execute(r.Context(), updateskill.Command{
		OrganizationID: h.organizationID(r),
		SkillID:        r.PathValue("skillId"),
		Name:           req.Name,
		Description:    req.Description,
		Content:        req.Content,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update skill")
		return
	}
	httputil.WriteJSON(w, http.StatusOK, toSkillDTO(resp.Skill))
}

func (h *Handler) DeleteSkill(w http.ResponseWriter, r *http.Request) {
	_, err := h.deleteSkill.Execute(r.Context(), deleteskill.Command{
		OrganizationID: h.organizationID(r),
		SkillID:        r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete skill")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
