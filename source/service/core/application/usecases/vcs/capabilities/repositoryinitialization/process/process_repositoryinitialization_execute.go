package process

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	envlib "naokiagents/service/core/application/library/environments"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/library/payload"
	proclib "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process/library"
	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/services/ecosystem"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := payload.DecodePayload(cmd.Payload)
	if err != nil {
		return Response{Status: job.LogStatusUnworkable, Note: "bad payload: " + err.Error()}, nil
	}
	track := u.trackSetup(p.ProjectID, p.SetupID)
	resp, err := u.execute(ctx, cmd, p, track)
	track.finish(ctx, resp, err)
	return resp, err
}

func (u *UseCase) execute(ctx context.Context, cmd Command, p payload.Payload, track *setupTracker) (Response, error) {

	tmpl, err := u.templates.GetByID(ctx, p.TemplateID)
	if err != nil {
		return Response{}, fmt.Errorf("get template: %w", err)
	}
	if tmpl == nil {
		return Response{Status: job.LogStatusUnworkable, Note: "template not found: " + p.TemplateID}, nil
	}

	inst, err := u.installations.GetByID(ctx, p.InstallationID)
	if err != nil {
		return Response{}, fmt.Errorf("get installation: %w", err)
	}
	if inst == nil {
		return Response{Status: job.LogStatusUnworkable, Note: "installation not found: " + p.InstallationID}, nil
	}

	parseResult, err := u.parser.Parse(ctx, []byte(tmpl.Naokifile))
	if err != nil {
		return Response{Status: job.LogStatusUnworkable, Note: "parse naokifile: " + err.Error()}, nil
	}
	nf := parseResult.Naokifile

	track.advance(ctx, vcs.LinkSetupPreparing, "")
	buildCtx, buildCancel := context.WithTimeout(ctx, defaultBuildTimeout)
	defer buildCancel()
	buildOut, err := u.buildImage.Execute(buildCtx, buildimage.Command{Naokifile: nf})
	if err != nil {
		return Response{}, fmt.Errorf("build image: %w", err)
	}

	bootOut, err := u.bootstrap.Execute(ctx, bootstrap.Command{
		Image:          buildOut.ImageRef,
		ResourceLimits: envlib.LimitsFromNaokifile(nf.MergedWorkflowsEnvironment()),
		NetworkMode:    ecosystem.NetBridge,
		JobID:          cmd.JobID,
		Labels: map[string]string{
			"naoki.job_id":   cmd.JobID,
			"naoki.phase":    "repository-initialization",
			"naoki.repo_key": p.RepositoryName,
		},
	})
	if err != nil {
		return Response{}, fmt.Errorf("bootstrap environment: %w", err)
	}
	sess := bootOut.Session
	defer sess.Close()

	wsEnv := sess.Pod()
	workdir := sess.ExecWorkingDir()

	track.advance(ctx, vcs.LinkSetupInstalling, "")
	if len(tmpl.Installation) > 0 {
		install := make(naokifile.Script, len(tmpl.Installation))
		for i, s := range tmpl.Installation {
			run := s.Run
			if s.Workdir != "" {
				run = fmt.Sprintf("cd %s && %s", s.Workdir, s.Run)
			}
			install[i] = naokifile.Action{Kind: naokifile.ActionRun, Run: run}
		}
		stepOut, stepErr := u.shellSteps.Execute(ctx, shellsteps.Command{
			Pod:        wsEnv,
			WorkingDir: workdir,
			Script:     install,
			Logger:     u.log,
		})
		if stepErr != nil {
			return Response{}, fmt.Errorf("installation steps: %w", stepErr)
		}
		if stepOut.ExitCode != 0 {
			return Response{
				Status: job.LogStatusFailed,
				Note:   fmt.Sprintf("installation step exit %d: %s", stepOut.ExitCode, stepOut.LastStderr),
			}, nil
		}
	}

	if setup, ok := nf.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, setupCancel := context.WithTimeout(ctx, defaultSetupTimeout)
		stepOut, stepErr := u.shellSteps.Execute(setupCtx, shellsteps.Command{
			Pod:        wsEnv,
			WorkingDir: workdir,
			Script:     setup,
			Logger:     u.log,
		})
		setupCancel()
		if stepErr != nil {
			return Response{}, fmt.Errorf("setup: %w", stepErr)
		}
		if stepOut.ExitCode != 0 {
			return Response{
				Status: job.LogStatusFailed,
				Note:   fmt.Sprintf("setup exit %d: %s", stepOut.ExitCode, stepOut.LastStderr),
			}, nil
		}
	}

	encoded := base64.StdEncoding.EncodeToString([]byte(tmpl.Naokifile))
	writeRes, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf(
			"mkdir -p .naoki && echo %s | base64 -d > .naoki/NAOKIFILE", encoded,
		)},
		workdir,
	)
	if err != nil {
		return Response{}, fmt.Errorf("write naokifile: %w", err)
	}
	if writeRes.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("write naokifile exit %d: %s", writeRes.ExitCode, writeRes.Stderr),
		}, nil
	}

	// Before the first `git add -A`, and after everything that installs
	// dependencies: whatever is not ignored by now becomes repository content.
	if res, err := proclib.EnsureGitignore(ctx, wsEnv, workdir); err != nil {
		return Response{}, fmt.Errorf("write gitignore: %w", err)
	} else if res.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("write gitignore exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	track.advance(ctx, vcs.LinkSetupCreatingRepository, "")
	owner := inst.AccountLogin
	if inst.AccountType == vcs.AccountTypeUser {
		owner = ""
	}
	provider, err := u.providerRegistry.ForInstallation(ctx, inst.InstallationRID)
	if err != nil {
		return Response{}, fmt.Errorf("get provider: %w", err)
	}
	created, err := provider.CreateRepository(ctx, owner, vcs.CreateRepoInput{
		Name:        p.RepositoryName,
		Description: p.Description,
		Private:     p.Private,
	})
	if err != nil {
		if errors.Is(err, vcs.ErrRepoNameConflict) {
			return Response{
				Status: job.LogStatusFailed,
				Note:   "repository name already exists under this account",
			}, nil
		}
		return Response{}, fmt.Errorf("create repository: %w", err)
	}

	cloneURL, err := provider.InstallationCloneURL(ctx, owner, p.RepositoryName)
	if err != nil {
		return Response{}, fmt.Errorf("mint clone url: %w", err)
	}

	gitEnv := "GIT_AUTHOR_NAME=Naoki GIT_AUTHOR_EMAIL=naoki-setup@example.com GIT_COMMITTER_NAME=Naoki GIT_COMMITTER_EMAIL=naoki-setup@example.com"

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "init", "-b", "main"},
		workdir,
	); err != nil {
		return Response{}, fmt.Errorf("git init: %w", err)
	} else if res.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git init exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "remote", "add", "origin", cloneURL},
		workdir,
	); err != nil {
		return Response{}, fmt.Errorf("git remote add: %w", err)
	} else if res.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git remote add exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "add", "-A"},
		workdir,
	); err != nil {
		return Response{}, fmt.Errorf("git add: %w", err)
	} else if res.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git add exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	commitRes, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf(
			"%s git -C %s commit -m 'Initial commit from Naoki template'",
			gitEnv, workdir,
		)},
		workdir,
	)
	if err != nil {
		return Response{}, fmt.Errorf("git commit: %w", err)
	}
	if commitRes.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git commit exit %d: %s", commitRes.ExitCode, commitRes.Stderr),
		}, nil
	}

	pushRes, err := wsEnv.Exec(ctx,
		[]string{"/bin/sh", "-c", fmt.Sprintf(
			"%s git -C %s push --force origin main", gitEnv, workdir,
		)},
		workdir,
	)
	if err != nil {
		return Response{}, fmt.Errorf("git push: %w", err)
	}
	if pushRes.ExitCode != 0 {
		return Response{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git push exit %d: %s", pushRes.ExitCode, pushRes.Stderr),
		}, nil
	}

	txCtx, tx, err := u.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	repo, err := u.repos.Upsert(txCtx, vcs.Repository{
		InstallationID: inst.ID,
		RepositoryRID:  created.RepoID,
		FullName:       created.FullName,
	})
	if err != nil {
		return Response{}, fmt.Errorf("upsert repository: %w", err)
	}

	linkID, err := u.links.Create(txCtx, vcs.RepositoryLink{
		ProjectID:       p.ProjectID,
		RepositoryID:    repo.ID,
		DefaultBranch:   "main",
		CreatedByUserID: p.UserID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create link: %w", err)
	}

	if err := u.naokifiles.EnsureUnconfigured(txCtx, repo.ID); err != nil {
		return Response{}, fmt.Errorf("ensure naokifile workspace: %w", err)
	}

	if _, err := u.jobDispatch.Enqueue(txCtx, naokifileenqueue.JobRequest{RepositoryID: repo.ID}); err != nil {
		return Response{}, fmt.Errorf("enqueue naokifile evaluation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}
	track.linkID = linkID

	// Enqueue existing TODO+Naoki-assigned tickets now that the repo link exists.
	if u.evalEnqueuer != nil && u.tickets != nil && u.trackers != nil {
		trackerList, _, _ := u.trackers.ListByProject(ctx, p.ProjectID, 0, 100)
		for _, tr := range trackerList {
			ticketList, _, _ := u.tickets.ListByTracker(ctx, tr.ID, 0, 1000)
			for _, t := range ticketList {
				_, _ = u.evalEnqueuer.EnqueueIfWorkable(ctx, t.ID)
			}
		}
	}

	return Response{
		Status: job.LogStatusSucceeded,
		Note:   fmt.Sprintf("initialized %s", created.FullName),
	}, nil
}
