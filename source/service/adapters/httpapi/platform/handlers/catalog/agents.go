package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/requestscope"
	"naokiagents/service/adapters/httpapi/platform/internal/usecasehttperr"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	getagent "naokiagents/service/core/application/usecases/organizations/resources/agents/get"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	"naokiagents/service/infrastructure/di"
)

func (h *Handler) ListAgents(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*listagents.UseCase](scope)
	resp, err := uc.Execute(r.Context(), listagents.Command{})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "list agents")
		return
	}

	items := make([]AgentDTO, len(resp.Agents))
	for i, a := range resp.Agents {
		dto := toAgentDTO(a)
		dto.AvatarSignedURL = resp.AvatarSignedURLs[a.ID]
		items[i] = dto
	}

	httputil.WriteJSON(w, http.StatusOK, ListAgentsResponse{Agents: items})
}

func (h *Handler) GetAgent(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*getagent.UseCase](scope)
	resp, err := uc.Execute(r.Context(), getagent.Command{
		AgentID: r.PathValue("agentId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "get agent")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, AgentDetailDTO{
		AgentDTO: toAgentDTO(resp.Agent),
		SkillIDs: resp.SkillIDs,
	})
}

func (h *Handler) CreateAgent(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*createagent.UseCase](scope)

	var req CreateAgentRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := uc.Execute(r.Context(), createagent.Command{
		Name:        req.Name,
		Description: req.Description,
		Status:      parseAgentStatus(req.Status),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "create agent")
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toAgentDTO(resp.Agent))
}

func (h *Handler) UpdateAgent(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*updateagent.UseCase](scope)

	var req UpdateAgentRequest
	if err := httputil.DecodeBody(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	cmd := updateagent.Command{
		AgentID:     r.PathValue("agentId"),
		Name:        req.Name,
		Description: req.Description,
	}
	if req.Status != nil {
		st := parseAgentStatus(*req.Status)
		cmd.Status = &st
	}

	resp, err := uc.Execute(r.Context(), cmd)
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "update agent")
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toAgentDTO(resp.Agent))
}

func (h *Handler) DeleteAgent(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*deleteagent.UseCase](scope)
	_, err = uc.Execute(r.Context(), deleteagent.Command{
		AgentID: r.PathValue("agentId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "delete agent")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) LinkAgentSkill(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*linkagentskill.UseCase](scope)
	_, err = uc.Execute(r.Context(), linkagentskill.Command{
		AgentID: r.PathValue("agentId"),
		SkillID: r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "link agent skill")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) UnlinkAgentSkill(w http.ResponseWriter, r *http.Request) {
	scope, err := requestscope.Get(r.Context())
	if err != nil {
		requestscope.WriteMissingScope(w)
		return
	}

	uc := di.Resolve[*unlinkagentskill.UseCase](scope)
	_, err = uc.Execute(r.Context(), unlinkagentskill.Command{
		AgentID: r.PathValue("agentId"),
		SkillID: r.PathValue("skillId"),
	})
	if err != nil {
		usecasehttperr.WriteUseCaseError(w, err, "unlink agent skill")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
