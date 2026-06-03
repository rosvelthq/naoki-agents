package repositoryinitialization

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	orchestration "naokiagents/service/core/application/services/orchestration"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	build_image "naokiagents/service/core/application/usecases/workspace/build_image"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Config holds resource limits and timeouts for the handler.
// Zero values are replaced with defaults.
type Config struct {
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64
	SetupTimeout  time.Duration
	BuildTimeout  time.Duration
}

const (
	defaultCPUCores      = 2.0
	defaultMemoryBytes   = 4 << 30  // 4 GiB
	defaultDiskSizeBytes = 10 << 30 // 10 GiB
	defaultSetupTimeout  = 10 * time.Minute
	defaultBuildTimeout  = 15 * time.Minute
)

func (c Config) withDefaults() Config {
	if c.CPUCores == 0 {
		c.CPUCores = defaultCPUCores
	}
	if c.MemoryBytes == 0 {
		c.MemoryBytes = defaultMemoryBytes
	}
	if c.DiskSizeBytes == 0 {
		c.DiskSizeBytes = defaultDiskSizeBytes
	}
	if c.SetupTimeout == 0 {
		c.SetupTimeout = defaultSetupTimeout
	}
	if c.BuildTimeout == 0 {
		c.BuildTimeout = defaultBuildTimeout
	}
	return c
}

// Handler runs the REPOSITORY_INITIALIZATION pipeline for a single claimed job.
type Handler struct {
	templates        output.TemplateRepository
	installations    output.VCSInstallationRepository
	providerRegistry output.VCSProviderRegistry
	parser           output.NaokifileParser
	buildImage       *build_image.UseCase
	bootstrap        *bootstrap.UseCase
	shellSteps       *posix_shell_steps.UseCase
	repos            output.VCSRepositoryRepository
	links            output.VCSRepositoryLinkRepository
	txMgr            output.TxManager
	enqueueEval      orchestration.Service
	broadcast        interfaces.BroadcastService
	cfg              Config
	log              output.Logger
}

func New(
	templates output.TemplateRepository,
	installations output.VCSInstallationRepository,
	providerRegistry output.VCSProviderRegistry,
	parser output.NaokifileParser,
	buildImage *build_image.UseCase,
	bootstrap *bootstrap.UseCase,
	shellSteps *posix_shell_steps.UseCase,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	txMgr output.TxManager,
	enqueueEval orchestration.Service,
	broadcast interfaces.BroadcastService,
	cfg Config,
	log output.Logger,
) *Handler {
	return &Handler{
		templates:        templates,
		installations:    installations,
		providerRegistry: providerRegistry,
		parser:           parser,
		buildImage:       buildImage,
		bootstrap:        bootstrap,
		shellSteps:       shellSteps,
		repos:            repos,
		links:            links,
		txMgr:            txMgr,
		enqueueEval:      enqueueEval,
		broadcast:        broadcast,
		cfg:              cfg.withDefaults(),
		log:              log,
	}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (h *Handler) Kind() job.Kind { return job.KindRepositoryInitialization }

// IsHandleable verifies the payload is decodable. Projects support N repos.
func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	if _, err := DecodePayload(j.Payload); err != nil {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "bad payload: " + err.Error(), BlockKind: interfaces.WorkerBlockCritical}, nil
	}
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

// Handle executes the full repository initialization pipeline.
func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "bad payload: " + err.Error()}, nil
	}

	_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobClaimed{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind)})

	result, handlerErr := h.handle(ctx, j, p)

	if handlerErr != nil {
		_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobFinished{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind), Result: string(job.LogStatusFailed)})
	} else {
		_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobFinished{ProjectID: p.ProjectID, JobID: j.ID, JobKind: string(j.Kind), Result: string(result.Status)})
	}

	return result, handlerErr
}

func (h *Handler) handle(ctx context.Context, j job.Job, p Payload) (interfaces.WorkerHandlerResult, error) {
	tmpl, err := h.templates.GetByID(ctx, p.TemplateID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("get template: %w", err)
	}
	if tmpl == nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "template not found: " + p.TemplateID}, nil
	}

	inst, err := h.installations.GetByID(ctx, p.InstallationID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("get installation: %w", err)
	}
	if inst == nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "installation not found: " + p.InstallationID}, nil
	}

	parseResult, err := h.parser.Parse(ctx, []byte(tmpl.Naokifile))
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusUnworkable, Note: "parse naokifile: " + err.Error()}, nil
	}
	nf := parseResult.Naokifile

	buildCtx, buildCancel := context.WithTimeout(ctx, h.cfg.BuildTimeout)
	defer buildCancel()
	buildOut, err := h.buildImage.Execute(buildCtx, build_image.Command{Naokifile: nf})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("build image: %w", err)
	}

	rtLim := nf.Workflows.Runtime.ResolvedLimits()
	bootOut, err := h.bootstrap.Execute(ctx, bootstrap.Command{
		Image: buildOut.ImageRef,
		ResourceLimits: output.ResourceLimits{
			CPUCores:      rtLim.CPUCores,
			MemoryBytes:   rtLim.MemoryBytes,
			DiskSizeBytes: h.cfg.DiskSizeBytes,
		},
		NetworkMode: output.NetworkBridge,
		JobID:       j.ID,
		Labels: map[string]string{
			"naoki.job_id":   j.ID,
			"naoki.phase":    "repository-initialization",
			"naoki.repo_key": p.RepositoryName,
		},
	})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("bootstrap environment: %w", err)
	}
	sess := bootOut.Session
	defer sess.Close()

	wsEnv := sess.Environment()
	workdir := sess.ExecWorkingDir()

	if len(tmpl.Installation) > 0 {
		steps := make([]naokifile.Step, len(tmpl.Installation))
		for i, s := range tmpl.Installation {
			run := s.Run
			if s.Workdir != "" {
				run = fmt.Sprintf("cd %s && %s", s.Workdir, s.Run)
			}
			steps[i] = naokifile.Step{Run: run}
		}
		stepOut, stepErr := h.shellSteps.Execute(ctx, posix_shell_steps.Command{
			Environment: wsEnv,
			WorkingDir:  workdir,
			Steps:       steps,
			Logger:      h.log,
		})
		if stepErr != nil {
			return interfaces.WorkerHandlerResult{}, fmt.Errorf("installation steps: %w", stepErr)
		}
		if stepOut.ExitCode != 0 {
			return interfaces.WorkerHandlerResult{
				Status: job.LogStatusFailed,
				Note:   fmt.Sprintf("installation step exit %d: %s", stepOut.ExitCode, stepOut.LastStderr),
			}, nil
		}
	}

	if setup, ok := nf.Workflows.Scripts[naokifile.SetupScriptName]; ok {
		setupCtx, setupCancel := context.WithTimeout(ctx, h.cfg.SetupTimeout)
		stepOut, stepErr := h.shellSteps.Execute(setupCtx, posix_shell_steps.Command{
			Environment: wsEnv,
			WorkingDir:  workdir,
			Steps:       setup.Steps,
			Logger:      h.log,
		})
		setupCancel()
		if stepErr != nil {
			return interfaces.WorkerHandlerResult{}, fmt.Errorf("setup: %w", stepErr)
		}
		if stepOut.ExitCode != 0 {
			return interfaces.WorkerHandlerResult{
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
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("write naokifile: %w", err)
	}
	if writeRes.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("write naokifile exit %d: %s", writeRes.ExitCode, writeRes.Stderr),
		}, nil
	}

	owner := inst.AccountLogin
	if inst.AccountType == vcs.AccountTypeUser {
		owner = ""
	}
	provider, err := h.providerRegistry.ForInstallation(ctx, inst.InstallationRID)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("get provider: %w", err)
	}
	created, err := provider.CreateRepository(ctx, owner, vcs.CreateRepoInput{
		Name:        p.RepositoryName,
		Description: p.Description,
		Private:     p.Private,
	})
	if err != nil {
		if errors.Is(err, vcs.ErrRepoNameConflict) {
			return interfaces.WorkerHandlerResult{
				Status: job.LogStatusFailed,
				Note:   "repository name already exists under this account",
			}, nil
		}
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("create repository: %w", err)
	}

	cloneURL, err := provider.InstallationCloneURL(ctx, owner, p.RepositoryName)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("mint clone url: %w", err)
	}

	gitEnv := "GIT_AUTHOR_NAME=Naoki GIT_AUTHOR_EMAIL=naoki-setup@example.com GIT_COMMITTER_NAME=Naoki GIT_COMMITTER_EMAIL=naoki-setup@example.com"

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "init", "-b", "main"},
		workdir,
	); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("git init: %w", err)
	} else if res.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git init exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "remote", "add", "origin", cloneURL},
		workdir,
	); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("git remote add: %w", err)
	} else if res.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git remote add exit %d: %s", res.ExitCode, res.Stderr),
		}, nil
	}

	if res, err := wsEnv.Exec(ctx,
		[]string{"git", "-C", workdir, "add", "-A"},
		workdir,
	); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("git add: %w", err)
	} else if res.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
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
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("git commit: %w", err)
	}
	if commitRes.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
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
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("git push: %w", err)
	}
	if pushRes.ExitCode != 0 {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusFailed,
			Note:   fmt.Sprintf("git push exit %d: %s", pushRes.ExitCode, pushRes.Stderr),
		}, nil
	}

	txCtx, tx, err := h.txMgr.Begin(ctx)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	repo, err := h.repos.Upsert(txCtx, vcs.Repository{
		InstallationID: inst.ID,
		RepositoryRID:  created.RepoID,
		FullName:       created.FullName,
	})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("upsert repository: %w", err)
	}

	if _, err := h.links.Create(txCtx, vcs.RepositoryLink{
		ProjectID:       p.ProjectID,
		RepositoryID:    repo.ID,
		DefaultBranch:   "main",
		CreatedByUserID: p.UserID,
	}); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("create link: %w", err)
	}

	if _, err := h.enqueueEval.EnqueueEvaluation(txCtx, repo.ID, ""); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("enqueue naokifile evaluation: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("commit tx: %w", err)
	}

	return interfaces.WorkerHandlerResult{
		Status: job.LogStatusSucceeded,
		Note:   fmt.Sprintf("initialized %s", created.FullName),
	}, nil
}
