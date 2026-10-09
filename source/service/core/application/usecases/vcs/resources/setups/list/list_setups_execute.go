package list

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/vcs"
)

// stoppedMessage explains a setup whose job ended without saying how: it was
// cancelled, expired, or ran on a version that did not report.
const stoppedMessage = "The setup stopped before finishing."

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, errors.New("project is required")
	}
	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}
	rows, err := u.setups.ListByProject(ctx, cmd.ProjectID, listLimit)
	if err != nil {
		return Response{}, fmt.Errorf("list link setups: %w", err)
	}
	out := Response{Setups: make([]Setup, 0, len(rows))}
	if len(rows) == 0 {
		return out, nil
	}
	links, err := u.links.ListByProjectWithRepo(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("list repository links: %w", err)
	}
	linked := make(map[string]vcs.RepositoryLinkWithRepo, len(links))
	repoIDs := make([]string, 0, len(links))
	for _, l := range links {
		linked[l.Link.ID] = l
		repoIDs = append(repoIDs, l.Repository.ID)
	}
	workspaces, err := u.naokifiles.ListWorkspacesByRepoIDs(ctx, repoIDs)
	if err != nil {
		return Response{}, fmt.Errorf("list naokifile workspaces: %w", err)
	}

	for _, s := range rows {
		view := Setup{
			ID:             s.ID,
			TemplateID:     s.TemplateID,
			RepositoryName: s.RepositoryName,
			LinkID:         s.LinkID,
			Stage:          Stage(s.Stage),
			Error:          s.Error,
			CreatedAt:      s.CreatedAt,
			UpdatedAt:      s.UpdatedAt,
		}
		switch s.Stage {
		case vcs.LinkSetupLinked, vcs.LinkSetupReady:
			l, ok := linked[s.LinkID]
			if !ok {
				// The link was removed since: nothing left to report.
				continue
			}
			view.RepoFullName = l.Repository.FullName
			if s.Stage == vcs.LinkSetupReady {
				view.Stage = StageReady
				break
			}
			view.Stage, view.Error, err = u.afterLink(ctx, l.Repository.ID, workspaces[l.Repository.ID].Status, workspaces[l.Repository.ID].LastError)
			if err != nil {
				return Response{}, err
			}
			if view.Stage == StageReady {
				u.latchReady(ctx, s.ID)
			}
		case vcs.LinkSetupFailed:
		default:
			if u.jobEnded(ctx, s.JobID) {
				view.Stage = StageFailed
				if view.Error == "" {
					view.Error = stoppedMessage
				}
			}
		}
		out.Setups = append(out.Setups, view)
	}
	return out, nil
}

// afterLink reads where the linked repository stands: its NAOKIFILE
// evaluation decides ready/failed, and while it runs the latest image build
// says whether the image is being built or verified.
func (u *UseCase) afterLink(ctx context.Context, repoID string, status naokifile.WorkspaceStatus, lastError string) (Stage, string, error) {
	switch status {
	case naokifile.WorkspaceStatusRunnable, naokifile.WorkspaceStatusDisabled:
		return StageReady, "", nil
	case naokifile.WorkspaceStatusFailed:
		return StageFailed, lastError, nil
	}
	build, err := u.imageBuilds.GetLatest(ctx, repoID)
	if err != nil {
		return "", "", fmt.Errorf("latest image build: %w", err)
	}
	if build == nil {
		return StageEvaluating, "", nil
	}
	switch build.Status {
	case repoimagebuild.StatusPending, repoimagebuild.StatusBuilding:
		return StageBuildingImage, "", nil
	case repoimagebuild.StatusFailed:
		return StageFailed, build.Error, nil
	}
	switch build.SmokeStatus {
	case repoimagebuild.SmokeStatusPending, "":
		return StageVerifyingImage, "", nil
	case repoimagebuild.SmokeStatusFailed:
		return StageFailed, smokeError(build), nil
	}
	// The image passed its check and the NAOKIFILE is being evaluated again: a
	// push re-evaluating a repository that was already ready.
	return StageReady, "", nil
}

// latchReady records that the setup reached ready, so the re-evaluations and
// rebuilds every later push triggers never show the setup again. Best effort:
// an unrecorded latch only means the next read derives it again.
func (u *UseCase) latchReady(ctx context.Context, setupID string) {
	if err := u.setups.Advance(ctx, setupID, vcs.LinkSetupReady, "", ""); err != nil {
		slog.Warn("link setup ready not recorded", "setup", setupID, "err", err)
	}
}

func smokeError(b *repoimagebuild.Build) string {
	if b.SmokeFailedIn == "" {
		return "The image did not pass its check."
	}
	return fmt.Sprintf("The image did not pass its check (%s exited %d).", b.SmokeFailedIn, b.SmokeExitCode)
}

// jobEnded reports whether the setup's job is over although the setup never
// heard how. Unknown jobs and lookup errors are not treated as ended: a wrong
// "failed" is worse than a stage that lags.
func (u *UseCase) jobEnded(ctx context.Context, jobID string) bool {
	if jobID == "" || u.jobs == nil {
		return false
	}
	j, err := u.jobs.GetByID(ctx, jobID)
	if err != nil || j == nil {
		return false
	}
	return j.Status == job.StatusFinished
}
