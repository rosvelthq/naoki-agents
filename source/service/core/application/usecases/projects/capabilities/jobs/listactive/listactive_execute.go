package listactive

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// panelKinds are the jobs the project's job panel follows: setting up a
// repository and evaluating its NAOKIFILE. Other jobs carry the project key
// too (environment boots, ticket evaluations) and have their own surfaces.
var panelKinds = map[job.Kind]bool{
	job.KindRepositoryInitialization: true,
	job.KindNaokifileEvaluation:      true,
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("project id is required")
	}
	// The queue only knows keys: the project's own, plus those of the
	// repositories linked to it (what a repository job declares).
	links, err := h.links.ListByProject(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list project repository links: %w", err)
	}
	keys := []string{job.ProjectKey(cmd.ProjectID)}
	for _, l := range links {
		keys = append(keys, job.RepositoryKey(l.RepositoryID))
	}
	jobs, err := h.queue.ListByKeys(ctx, keys, true)
	if err != nil {
		return Response{}, fmt.Errorf("list active project jobs: %w", err)
	}
	views := make([]JobView, 0, len(jobs))
	for _, j := range jobs {
		if !panelKinds[j.Kind] {
			continue
		}
		views = append(views, JobView{
			ID:        j.ID,
			Kind:      j.Kind.String(),
			Status:    j.Status.String(),
			CreatedAt: j.CreatedAt,
		})
	}
	return Response{Jobs: views}, nil
}
