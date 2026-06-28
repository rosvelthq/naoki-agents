package assistantplan

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/ticketcontext"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/core/ports/output"
)

// Narrow interfaces decouple the plan tools from the concrete use cases.
type (
	backlogGenerator interface {
		Execute(ctx context.Context, cmd generatebacklog.Command) (generatebacklog.Response, error)
	}
	projectFromBacklogCreator interface {
		Execute(ctx context.Context, cmd createbacklog.Command) (createbacklog.Response, error)
	}
)

type service struct {
	generate backlogGenerator
	create   projectFromBacklogCreator
	log      output.Logger
}

var _ interfaces.AssistantPlanService = (*service)(nil)

// NewService builds the planning-tools service.
func NewService(generate backlogGenerator, create projectFromBacklogCreator, log output.Logger) interfaces.AssistantPlanService {
	if generate == nil {
		panic("assistant plan: backlog generator is required")
	}
	if create == nil {
		panic("assistant plan: project-from-backlog creator is required")
	}
	if log == nil {
		panic("assistant plan: logger is required")
	}
	return &service{generate: generate, create: create, log: log}
}

type toolBinding struct {
	svc       *service
	orgID     string
	accountID string
}

func (s *service) Tools(organizationID, accountID string) []agentloopsvc.Tool {
	if organizationID == "" {
		panic(fmt.Sprintf("assistant plan: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	if accountID == "" {
		panic("assistant plan: account id is required")
	}
	b := toolBinding{svc: s, orgID: organizationID, accountID: accountID}
	return []agentloopsvc.Tool{
		&planBacklogTool{b},
		&createProjectFromPlanTool{b},
	}
}
