// Package smokeorch is the [finalize_repo_eval.SmokeRunner]
// adapter that wires the project-level smoke phase into the
// build pipeline.
//
// Responsibilities (per IP-184/16, parity-aligned with EXEC preflight):
//   - Look up the project that owns the repo (via repo links).
//   - Materialize WORKFLOWS.RUNTIME.{ENVS,SECRETS} from project_envs +
//     the secret vault. Unresolved declarations trip a terminal
//     awaiting-configuration gate (same policy as EXEC): smoke does not run.
//   - Stream the repo snapshot at the same base branch EXEC clones
//     from (link.DefaultBranch), directly
//     from the VCS provider's archive endpoint — no local clone, no
//     temp dir.
//   - Hand everything to [smoke_repo_image] which calls the smoker and
//     persists the verdict.
package smokeorch

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domainlog "naokiagents/service/core/domain/log"

	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	"naokiagents/service/core/application/usecases/workspace/smoke_image"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// Orchestrator implements [finalize_repo_eval.SmokeRunner].
type Orchestrator struct {
	repos      output.VCSRepositoryRepository
	links      output.VCSRepositoryLinkRepository
	registry   output.VCSProviderRegistry
	envs       output.ProjectEnvRepository
	resolveEnv resolveenv.Service
	builds     output.RepoImageBuildRepository
	smoke      *smoke_repo_image.UseCase
	logger     output.Logger
	now        func() time.Time
}

// New wires the orchestrator. now defaults to time.Now when nil; a nil logger discards output.
func New(
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	registry output.VCSProviderRegistry,
	envs output.ProjectEnvRepository,
	resolveEnv resolveenv.Service,
	builds output.RepoImageBuildRepository,
	smoke *smoke_repo_image.UseCase,
	logger output.Logger,
	now func() time.Time,
) *Orchestrator {
	if now == nil {
		now = time.Now
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Orchestrator{
		repos: repos, links: links, registry: registry,
		envs: envs, resolveEnv: resolveEnv,
		builds: builds, smoke: smoke, logger: logger, now: now,
	}
}

var _ finalize_repo_eval.SmokeRunner = (*Orchestrator)(nil)

// SmokeAfterBuild runs project-level smoke for a succeeded build.
func (o *Orchestrator) SmokeAfterBuild(ctx context.Context, in finalize_repo_eval.SmokeInput) (*finalize_repo_eval.SmokeFailure, error) {
	build, err := o.builds.GetByFingerprint(ctx, in.RepositoryID, in.Fingerprint)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: lookup build: %w", err)
	}
	if build == nil {
		return nil, fmt.Errorf("smokeorch: no build row for repo=%s fp=%s", in.RepositoryID, in.Fingerprint)
	}

	projectID, err := o.links.GetProjectIDByRepositoryID(ctx, in.RepositoryID)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: lookup project: %w", err)
	}
	if projectID == "" {
		// Repo not linked to any project — nothing to smoke against.
		return nil, o.recordSkip(ctx, build.ID, repoimagebuild.SkipReasonAwaitingConfiguration)
	}

	envs, err := o.envs.ListByProject(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: list project envs: %w", err)
	}
	overrides := make(map[string]string, len(envs))
	for _, e := range envs {
		overrides[e.Name] = e.Value
	}

	resolved, err := o.resolveEnv.ResolveRuntime(ctx, resolveenv.ResolveRuntimeInput{
		ProjectID:       projectID,
		Image:           in.Naokifile.Image,
		Runtime:         in.Naokifile.Workflows.Runtime,
		PerJobOverrides: overrides,
	})
	if err != nil {
		return nil, fmt.Errorf("smokeorch: resolve runtime: %w", err)
	}

	if len(resolved.UnboundEnvVars) > 0 || len(resolved.UnresolvedRefs) > 0 {
		if err := o.recordSkip(ctx, build.ID, repoimagebuild.SkipReasonAwaitingConfiguration); err != nil {
			return nil, fmt.Errorf("smokeorch: persist awaiting_configuration skip: %w", err)
		}
		msg := fmt.Sprintf(
			"awaiting_configuration: missing_secrets=%v unbound_envs=%v",
			resolved.UnresolvedRefs, resolved.UnboundEnvVars,
		)
		o.logger.Log(domainlog.NewWarn("smokeorch: strict configuration gate",
			domainlog.Fields(
				"build_id", build.ID,
				"repository_id", in.RepositoryID,
				"project_id", projectID,
				"unbound_envs", resolved.UnboundEnvVars,
				"unresolved_secrets", resolved.UnresolvedRefs,
			)))
		return nil, fmt.Errorf("%w: %s", finalize_repo_eval.ErrAwaitingConfiguration, msg)
	}

	repo, err := o.repos.GetByID(ctx, in.RepositoryID)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: get repo: %w", err)
	}
	if repo == nil {
		return nil, fmt.Errorf("smokeorch: repo %s not found", in.RepositoryID)
	}
	owner, name, err := splitFullName(repo.FullName)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: %w", err)
	}

	provider, err := o.registry.ForInstallation(ctx, repo.InstallationRID)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: provider: %w", err)
	}

	ref, err := o.resolveExecutionBaseRef(ctx, projectID, in.RepositoryID, repo.DefaultBranch)
	if err != nil {
		return nil, err
	}
	tarGZ, err := provider.TarballAt(ctx, owner, name, ref)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: fetch tarball: %w", err)
	}
	defer tarGZ.Close()

	gz, err := gzip.NewReader(tarGZ)
	if err != nil {
		return nil, fmt.Errorf("smokeorch: gunzip archive: %w", err)
	}
	defer gz.Close()

	res, err := o.smoke.Execute(ctx, smoke_repo_image.Command{
		BuildID:         build.ID,
		RepositoryID:    in.RepositoryID,
		Fingerprint:     in.Fingerprint,
		Digest:          in.Digest,
		ImageRef:        in.ImageRef,
		Naokifile:       in.Naokifile,
		RepoTar:         gz,
		ResolvedEnv:     resolved.EnvValues,
		ResolvedSecrets: resolved.SecretValues,
	})
	if err != nil {
		// Tool-class failures are wrapped with ErrSmokeFailed; the
		// worker translates *SmokeFailure into FeedbackSmokeFailed.
		// Anything else is infra-class — bubble it up.
		if errors.Is(err, smoke_repo_image.ErrSmokeFailed) {
			return &finalize_repo_eval.SmokeFailure{
				Workflow: res.FailedIn,
				LogTail:  res.LogTail,
			}, nil
		}
		return nil, err
	}
	return nil, nil
}

func (o *Orchestrator) resolveExecutionBaseRef(
	ctx context.Context,
	projectID, repositoryID, repositoryDefault string,
) (string, error) {
	links, err := o.links.ListByProjectWithRepo(ctx, projectID)
	if err != nil {
		return "", fmt.Errorf("smokeorch: list repo links: %w", err)
	}
	for _, lr := range links {
		if lr.Repository.ID != repositoryID {
			continue
		}
		if branch := strings.TrimSpace(lr.Link.DefaultBranch); branch != "" {
			return branch, nil
		}
		break
	}
	if branch := strings.TrimSpace(repositoryDefault); branch != "" {
		return branch, nil
	}
	return "main", nil
}

func (o *Orchestrator) recordSkip(ctx context.Context, buildID, reason string) error {
	return o.builds.UpdateSmoke(ctx, buildID, repoimagebuild.SmokeUpdate{
		Status:     repoimagebuild.SmokeStatusSkipped,
		SmokedAt:   o.now(),
		SkipReason: reason,
	})
}

// splitFullName parses "owner/repo" into its two segments. Anything
// else is a wiring bug — provider FullName values are populated from
// the GitHub API and always have this shape.
func splitFullName(full string) (string, string, error) {
	parts := strings.SplitN(full, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid full name %q", full)
	}
	return parts[0], parts[1], nil
}
