package supabasebranchprovision

import (
	"context"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	provision "naokiagents/service/core/application/usecases/projects/capabilities/supabaseticketbranches/provision"
	"naokiagents/service/core/domain/job"
)

type Handler struct{ provision *provision.UseCase }

func New(useCase *provision.UseCase) *Handler { return &Handler{provision: useCase} }
func (Handler) Kind() job.Kind                { return job.KindSupabaseBranchProvision }
func (Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}
func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	payload, err := supabasebranchprovision.Unmarshal(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "bad payload: " + err.Error()}, nil
	}
	if _, err := h.provision.Execute(ctx, provision.Command{OrganizationID: j.OrganizationID, AssignmentID: payload.AssignmentID}); err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
