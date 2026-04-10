package get

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs     output.OrganizationRepository
	projects output.ProjectRepository
}

func NewUseCase(
	orgs output.OrganizationRepository,
	projects output.ProjectRepository,
) *UseCase {
	return &UseCase{orgs: orgs, projects: projects}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	org, err := h.orgs.GetByAccountID(ctx, cmd.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return nil, fmt.Errorf("organization not found")
	}

	p, err := h.projects.GetByName(ctx, org.ID, cmd.Name)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("project not found: %s", cmd.Name)
	}

	repos, err := h.projects.ListRepositories(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list repositories: %w", err)
	}

	trackers, err := h.projects.ListIssTrackers(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("list issue trackers: %w", err)
	}

	directives, err := h.projects.ListDirectives(ctx, p.ID, nil)
	if err != nil {
		return nil, fmt.Errorf("list directives: %w", err)
	}

	repoItems := make([]RepoItem, len(repos))
	for i, r := range repos {
		repoItems[i] = RepoItem{
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		}
	}

	trackerItems := make([]TrackerItem, len(trackers))
	for i, t := range trackers {
		trackerItems[i] = TrackerItem{
			Adapter:     t.Adapter,
			DashboardID: t.DashboardID,
			Enabled:     t.Enabled,
		}
	}

	directiveItems := make([]DirectiveItem, len(directives))
	for i, d := range directives {
		directiveItems[i] = DirectiveItem{
			Kind:    d.Kind,
			Name:    d.Name,
			Content: d.Content,
		}
	}

	return &Response{
		Name:         p.Name,
		BaseBranch:   p.BaseBranch,
		Repositories: repoItems,
		IssTrackers:  trackerItems,
		Directives:   directiveItems,
	}, nil
}
