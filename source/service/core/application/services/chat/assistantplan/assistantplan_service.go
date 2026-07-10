package assistantplan

import (
	"context"

	"naokiagents/service/core/application/interfaces"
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
	accountID string
}

func (s *service) Tools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant plan: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&chooseDesignStyleTool{b},
		&planBacklogTool{b},
		&createProjectFromPlanTool{b},
	}
}

func (s *service) SimpleTools(accountID string) []agentloopsvc.Tool {
	if accountID == "" {
		panic("assistant plan: account id is required")
	}
	b := toolBinding{svc: s, accountID: accountID}
	return []agentloopsvc.Tool{
		&chooseDesignStyleExtendedTool{b},
		&createProjectSimpleTool{b},
	}
}
