package environmentlifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"naokiagents/service/core/application/interfaces"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/gitcloneurl"
	"naokiagents/service/core/application/library/gitpersist"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/services/agentruntime/tools/unit"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

// Teardown removes an environment's containers, drops its endpoints, and marks the
// row STOPPED. Unknown environments report STOPPED without error (idempotent).
//
// Before removing containers it best-effort commits and force-pushes dirty or
// unpushed workspace changes so ephemeral environments do not drop work.
func (s *EnvironmentLifecycleService) Teardown(ctx context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	if environmentID == "" {
		return interfaces.EnvironmentTeardownResult{}, errors.New("teardown_environment: id is required")
	}
	p, err := s.environments.GetByID(ctx, environmentID)
	if err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("get environment: %w", err)
	}
	if p == nil {
		return interfaces.EnvironmentTeardownResult{
			EnvironmentID: environmentID,
			Status:        string(domainenvironment.StatusStopped),
		}, nil
	}

	// The units of an environment are its endpoints, and they are already stored.
	// Asking the driver to discover them by label was a round trip for something the
	// database knows, and it needed a capability the remote protocol does not have.
	refs := s.storedUnitRefs(ctx, p.ID)
	s.emergencyPersist(ctx, p, refs)

	// One Destroy for the whole ecosystem, not one Remove per unit. That is what the
	// contract offers and what the remote protocol already did — its ref is the
	// project. The bridge behind it removes each unit for a driver whose refs are
	// containers, and treats a unit that is already gone as done, which is what the
	// old containersGone re-check existed to compensate for: removal is asynchronous,
	// so an error could mean "not confirmed yet" rather than "still there". That
	// distinction now lives one level down, per unit, where it can actually be made.
	if err := s.ecosystems.Destroy(ctx, ecosystem.EcosystemRef(p.ID)); err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("destroy ecosystem: %w", err)
	}

	p.Status = domainenvironment.StatusStopped
	_ = s.environments.DeleteEndpointsByEnvironmentID(ctx, p.ID)
	if err := s.environments.Update(ctx, *p); err != nil {
		return interfaces.EnvironmentTeardownResult{}, fmt.Errorf("mark stopped: %w", err)
	}
	envshared.PublishEnvironmentChanged(ctx, s.broadcast, p.TicketID, p.ID, string(p.Status), "")
	return interfaces.EnvironmentTeardownResult{
		EnvironmentID: p.ID,
		Status:        string(p.Status),
	}, nil
}

// containersGone was here. It re-listed after a failed Remove because removal is
// asynchronous, so an error could mean "not confirmed yet" rather than "still
// there", and leaving the row RUNNING when nothing remained stranded the environment
// as a zombie the UI kept offering. Destroy absorbs that: it treats a unit that is
// already gone as done and surfaces only real failures, so the compensation is no
// longer at this level guessing from the outside.

// storedUnitRefs is every distinct unit of the environment, from its endpoints.
// Several endpoints share one unit — one container publishing three ports is three
// rows — so they are deduplicated here.
func (s *EnvironmentLifecycleService) storedUnitRefs(ctx context.Context, environmentID string) []ecosystem.UnitRef {
	eps, err := s.environments.ListEndpointsByEnvironmentID(ctx, environmentID)
	if err != nil {
		slog.Warn("environment teardown: could not read endpoints; nothing to persist",
			"environment_id", environmentID, "err", err)
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]ecosystem.UnitRef, 0, len(eps))
	for _, ep := range eps {
		ref := strings.TrimSpace(ep.ContainerRef)
		if ref == "" {
			continue
		}
		if _, dup := seen[ref]; dup {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, ecosystem.UnitRef(ref))
	}
	return out
}

// exec binds one unit ref to the service so gitpersist keeps taking a handle.
func (s *EnvironmentLifecycleService) exec(ref ecosystem.UnitRef) unit.Executor {
	return boundUnit{svc: s.ecosystems, ref: ref}
}

type boundUnit struct {
	svc ecosystems
	ref ecosystem.UnitRef
}

func (b boundUnit) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	res, err := b.svc.Exec(ctx, b.ref, ecosystem.Command{Argv: argv, WorkDir: workdir})
	if err != nil {
		return unit.Result{}, err
	}
	return res, nil
}

func (s *EnvironmentLifecycleService) emergencyPersist(ctx context.Context, p *domainenvironment.Environment, refs []ecosystem.UnitRef) {
	envID := ""
	if p != nil {
		envID = p.ID
	}
	for _, ref := range refs {
		res, err := gitpersist.Persist(ctx, s.exec(ref), gitpersist.Options{
			Message:          gitpersist.DefaultEmergencyMessage,
			Force:            true,
			RefreshRemoteURL: s.refreshRemoteURLForContainer(p, ref),
		})
		if err != nil {
			slog.Warn("environment teardown: emergency git persist failed",
				"environment_id", envID,
				"container_id", ref,
				"err", err,
				"push_stderr", res.PushStderr,
			)
			continue
		}
	}
}

// refreshRemoteURLForContainer mints a fresh clone URL for the container's
// current origin owner/repo. Multi-service environments share one Environment
// row (one RepositoryID), so using only that id would rewrite every container
// remote to the same repo before force-push.
func (s *EnvironmentLifecycleService) refreshRemoteURLForContainer(
	p *domainenvironment.Environment,
	ref ecosystem.UnitRef,
) func(context.Context) (string, error) {
	if p == nil || s.ecosystems == nil || s.repos == nil || s.vcs == nil {
		return nil
	}
	if strings.TrimSpace(p.RepositoryID) == "" || strings.TrimSpace(string(ref)) == "" {
		return nil
	}
	repoID := p.RepositoryID
	return func(ctx context.Context) (string, error) {
		ws := agentlooptools.WorkspacePath
		res, err := s.exec(ref).Exec(ctx, []string{"git", "-C", ws, "remote", "get-url", "origin"}, ws)
		if err != nil {
			return "", err
		}
		if res.ExitCode != 0 {
			errText := strings.TrimSpace(res.Stderr)
			if errText == "" {
				errText = strings.TrimSpace(res.Stdout)
			}
			return "", fmt.Errorf("git remote get-url: exit %d: %s", res.ExitCode, errText)
		}
		owner, repo, err := gitcloneurl.OwnerRepoFromRemoteURL(strings.TrimSpace(res.Stdout))
		if err != nil {
			return "", err
		}
		row, err := s.repos.GetByID(ctx, repoID)
		if err != nil {
			return "", err
		}
		if row == nil {
			return "", fmt.Errorf("repository %s not found", repoID)
		}
		rid := strings.TrimSpace(row.InstallationRID)
		if rid == "" {
			return "", fmt.Errorf("repository %s has no installation rid", repoID)
		}
		return gitcloneurl.ForOwnerRepo(ctx, s.vcs, rid, owner, repo)
	}
}
