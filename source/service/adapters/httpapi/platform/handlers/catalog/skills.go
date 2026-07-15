package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListSkills(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*listskills.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listskills.Command{})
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
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*getskill.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getskill.Command{
		SkillID: r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get skill")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toSkillDTO(resp.Skill))
}

func (h *Handler) CreateSkill(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*createskill.UseCase](scope)

	var req CreateSkillRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), createskill.Command{
		Name:        req.Name,
		Description: req.Description,
		Content:     req.Content,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create skill")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toSkillDTO(resp.Skill))
}

func (h *Handler) UpdateSkill(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*updateskill.UseCase](scope)

	var req UpdateSkillRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), updateskill.Command{
		SkillID:     r.PathValue("skillId"),
		Name:        req.Name,
		Description: req.Description,
		Content:     req.Content,
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update skill")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toSkillDTO(resp.Skill))
}

func (h *Handler) DeleteSkill(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.MustGet[*deleteskill.UseCase](scope)
	_, err = uc.Execute(r.Context(), deleteskill.Command{
		SkillID: r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete skill")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
