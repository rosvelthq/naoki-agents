package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase]. It is injected once
// at bootstrap and shared across every Execute call.
type Config struct {
	// WorkspaceRoot is the host directory under which per-job, per-repo
	// clones are created, e.g. "/var/tmp/naoki-workspaces".
	WorkspaceRoot string

	// EvalImage is the OCI reference for the evaluation container image.
	EvalImage string

	// EvalModel is the LLM model passed to the [output.LLMClient]. Empty
	// means "let the adapter pick its default".
	EvalModel string

	// CPU, Memory, Disk limits for the evaluation container.
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64
}

// Default* constants are the plan-04 baseline; bootstrap may override.
const (
	DefaultEvalImage     = "docker.io/library/alpine:3.20"
	DefaultCPUCores      = 1.0
	DefaultMemoryBytes   = 1 << 30 // 1 GiB
	DefaultDiskSizeBytes = 2 << 30 // 2 GiB
)

func (c Config) withDefaults() Config {
	if c.EvalImage == "" {
		c.EvalImage = DefaultEvalImage
	}
	if c.CPUCores == 0 {
		c.CPUCores = DefaultCPUCores
	}
	if c.MemoryBytes == 0 {
		c.MemoryBytes = DefaultMemoryBytes
	}
	if c.DiskSizeBytes == 0 {
		c.DiskSizeBytes = DefaultDiskSizeBytes
	}
	return c
}

// UseCase orchestrates the evaluation pipeline:
//
//  1. Resolve topology (project + linked repos) from the ticket.
//  2. Spin up one sandbox per repo with the working tree mounted RO.
//  3. Inventory each container.
//  4. Run ONE LLM call across all inventories — a single agent reasons
//     over the whole project, not one per repo.
//  5. Parse the structured response into per-ticket evaluations.
//
// Failure semantics: all-or-none. Any error inside any step returns
// (Result{}, err) and the worker classifies it (crash → retry, tool → terminal).
type UseCase struct {
	runtime       output.ContainerRuntime
	git           output.GitWorkspace
	vcs           output.VCSProviderRegistry
	llm           output.LLMClient
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	projects      output.ProjectRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	cfg           Config
	now           func() time.Time
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

// NewUseCase constructs a UseCase. All ports are required.
func NewUseCase(
	runtime output.ContainerRuntime,
	git output.GitWorkspace,
	vcs output.VCSProviderRegistry,
	llm output.LLMClient,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	cfg Config,
) *UseCase {
	return &UseCase{
		runtime:       runtime,
		git:           git,
		vcs:           vcs,
		llm:           llm,
		tickets:       tickets,
		trackers:      trackers,
		projects:      projects,
		links:         links,
		installations: installations,
		cfg:           cfg.withDefaults(),
		now:           time.Now,
	}
}

// Execute is the entry point. See type doc for the pipeline.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if u.cfg.WorkspaceRoot == "" {
		return Result{}, errors.New("processevaluation: WorkspaceRoot is not configured")
	}
	if cmd.JobID == "" {
		return Result{}, errors.New("processevaluation: JobID is required")
	}
	// v1: a single primary ticket per evaluation. Plural commands are
	// reserved for follow-up evaluations after a CodeReview blocker
	// where prior context already exists; that path is plan-05+.
	if len(cmd.TicketIDs) != 1 {
		return Result{}, fmt.Errorf("processevaluation: v1 expects exactly one ticket, got %d", len(cmd.TicketIDs))
	}

	primary, err := u.tickets.GetByID(ctx, cmd.TicketIDs[0])
	if err != nil {
		return Result{}, fmt.Errorf("get ticket: %w", err)
	}
	if primary == nil {
		return Result{}, fmt.Errorf("ticket not found: %s", cmd.TicketIDs[0])
	}

	topo, err := resolveTopology(ctx, primary, u.trackers, u.projects, u.links, u.installations)
	if err != nil {
		return Result{}, err
	}

	// Per-job workspace dir: cleaned up unconditionally on return.
	jobDir := filepath.Join(u.cfg.WorkspaceRoot, cmd.JobID)
	defer func() { _ = os.RemoveAll(jobDir) }()

	inventories, cleanup, err := u.prepareSandboxes(ctx, cmd.JobID, topo.Repos)
	defer cleanup()
	if err != nil {
		return Result{}, err
	}

	evals, err := u.runAgent(ctx, primary, topo, inventories, cmd.TicketIDs)
	if err != nil {
		return Result{}, err
	}

	repoKeys := make([]string, 0, len(topo.Repos))
	for _, r := range topo.Repos {
		repoKeys = append(repoKeys, r.Key())
	}

	return Result{
		JobID:    cmd.JobID,
		Tickets:  evals,
		RepoKeys: repoKeys,
	}, nil
}

// repoInventory pairs a repo with the inventory text the agent will see.
type repoInventory struct {
	Repo      ResolvedRepo
	Inventory string
}

// prepareSandboxes clones every repo, opens a container per repo, runs
// the inventory script inside, and returns the gathered inventories. The
// returned cleanup func always wipes containers and workspaces — call it
// via defer regardless of error.
func (u *UseCase) prepareSandboxes(ctx context.Context, jobID string, repos []ResolvedRepo) (
	[]repoInventory, func(), error,
) {
	var (
		invs        []repoInventory
		containerIDs []string
		dirs         []string
	)
	cleanup := func() {
		for _, id := range containerIDs {
			_ = u.runtime.Stop(context.Background(), id, 5*time.Second)
			_ = u.runtime.Remove(context.Background(), id)
		}
		for _, d := range dirs {
			_ = os.RemoveAll(d)
		}
	}

	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return nil, cleanup, err
		}
		workspaceDir := filepath.Join(u.cfg.WorkspaceRoot, jobID, sanitizeRepoKey(repo.Key()))
		dirs = append(dirs, workspaceDir)

		// Resolve provider + clone URL on the host. Token-bearing URL
		// never enters the container.
		provider, err := u.vcs.ForInstallation(ctx, repo.InstallationID)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: resolve provider: %w", repo.Key(), err)
		}
		cloneURL, err := provider.InstallationCloneURL(ctx, repo.Owner, repo.Name)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: mint clone url: %w", repo.Key(), err)
		}
		if err := os.MkdirAll(filepath.Dir(workspaceDir), 0o755); err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: create workspace parent: %w", repo.Key(), err)
		}
		if err := u.git.Clone(ctx, cloneURL, repo.DefaultBranch, workspaceDir); err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: clone: %w", repo.Key(), err)
		}

		// macOS: /var/tmp is a symlink to /private/var/tmp; Kata's bind
		// mount refuses unresolved paths.
		mountHostPath, err := filepath.EvalSymlinks(workspaceDir)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: resolve workspace path: %w", repo.Key(), err)
		}

		cfg := output.ContainerConfig{
			Image: u.cfg.EvalImage,
			Mounts: []output.Mount{{
				HostPath:      mountHostPath,
				ContainerPath: "/workspace",
				ReadOnly:      true,
			}},
			Env:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
			WorkingDir:  "/workspace",
			NetworkMode: output.NetworkNone,
			JobID:       jobID,
			Labels: map[string]string{
				"naoki.job_id":   jobID,
				"naoki.repo_key": repo.Key(),
				"naoki.phase":    "evaluation",
			},
			Resources: output.ResourceLimits{
				CPUCores:      u.cfg.CPUCores,
				MemoryBytes:   u.cfg.MemoryBytes,
				DiskSizeBytes: u.cfg.DiskSizeBytes,
			},
		}
		containerID, err := u.runtime.Create(ctx, cfg)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: create container: %w", repo.Key(), err)
		}
		containerIDs = append(containerIDs, containerID)
		if err := u.runtime.Start(ctx, containerID); err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: start container: %w", repo.Key(), err)
		}

		out, err := u.runtime.Exec(ctx, containerID, []string{"/bin/sh", "-c", evalScript}, "/workspace")
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: exec: %w", repo.Key(), err)
		}
		if out.ExitCode != 0 {
			return nil, cleanup, fmt.Errorf("repo %s: inventory exit %d: %s",
				repo.Key(), out.ExitCode, strings.TrimSpace(out.Stderr))
		}
		invs = append(invs, repoInventory{Repo: repo, Inventory: out.Stdout})
	}
	return invs, cleanup, nil
}

// runAgent makes the SINGLE LLM call. The agent sees the ticket, all
// repo inventories, and is asked for a structured per-ticket verdict.
func (u *UseCase) runAgent(
	ctx context.Context,
	primary *ticket.Ticket,
	topo ResolvedTopology,
	inventories []repoInventory,
	expectedTickets []string,
) ([]TicketEvaluation, error) {
	user := buildUserPrompt(primary, topo, inventories, expectedTickets)
	resp, err := u.llm.Complete(ctx, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: systemPrompt},
		{Role: output.LLMRoleUser, Content: user},
	}, output.LLMCompleteOptions{Model: u.cfg.EvalModel})
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}
	if strings.TrimSpace(resp.Content) == "" {
		return nil, errors.New("llm: empty completion")
	}
	evals, err := parseEvaluation(resp.Content, expectedTickets)
	if err != nil {
		return nil, err
	}
	return evals, nil
}

// buildUserPrompt assembles the human-side message: ticket context, then
// each repository's inventory, then the requested JSON shape.
func buildUserPrompt(
	primary *ticket.Ticket,
	topo ResolvedTopology,
	invs []repoInventory,
	expectedTickets []string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Ticket\n\nID: %s\nName: %s\n\nDescription:\n%s\n\n",
		primary.ID, strings.TrimSpace(primary.Name), strings.TrimSpace(primary.Description))

	fmt.Fprintf(&b, "## Repositories (%d)\n\n", len(invs))
	for _, inv := range invs {
		fmt.Fprintf(&b, "### %s (default branch: %s)\n\n%s\n\n",
			inv.Repo.Key(), inv.Repo.DefaultBranch, strings.TrimSpace(inv.Inventory))
	}

	fmt.Fprintf(&b, "## Required output\n\nReturn ONLY a JSON object with this shape:\n\n")
	b.WriteString("```json\n{\n  \"tickets\": [\n")
	for i, id := range expectedTickets {
		fmt.Fprintf(&b, "    {\n      \"ticket_id\": %q,\n      \"complexity\": \"SIMPLE|STANDARD|COMPLEX\",\n      \"confidence\": 0,\n      \"summary\": \"3-5 sentence plan\",\n      \"reasoning\": \"why this verdict\"\n    }", id)
		if i < len(expectedTickets)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  ]\n}\n```\n\n")
	b.WriteString(`Field rules:
- "complexity" reflects the work the entire job (all repos together) requires; pick exactly one of SIMPLE, STANDARD, COMPLEX.
- "confidence" is 0..100; below 60 signals you would prefer to ask questions before proceeding.
- "summary" feeds the downstream execution job — be concrete about scope and order of operations.
`)
	return b.String()
}

// systemPrompt frames the evaluation task. The exact phrasing is exercised
// by a golden test so shifts are visible in review.
const systemPrompt = `You are Naoki, an agent evaluating a code repository.
Given the ticket and the repositories listed below, decide:
1. The complexity tier the work requires (SIMPLE, STANDARD, or COMPLEX).
2. Your confidence (0..100) that you understand the request well enough
   to proceed without further clarification.
3. A short, concrete plan summary that a downstream implementation agent
   could act on.
Respond with ONLY the JSON object described in the user message — no prose
before or after, no commentary in fields outside "reasoning".`

// evalScript is the inventory command run inside each repo container.
const evalScript = `set -eu
echo "### tree"
find /workspace -maxdepth 3 -type f -not -path '*/.git/*' | head -n 200
echo
echo "### manifests"
for f in README.md README package.json go.mod Cargo.toml pyproject.toml requirements.txt pom.xml build.gradle Gemfile; do
  if [ -f "/workspace/$f" ]; then
    echo "--- $f"
    head -c 4096 "/workspace/$f" || true
    echo
  fi
done
`

// sanitizeRepoKey turns "owner/name" into a filesystem-safe component.
func sanitizeRepoKey(k string) string {
	return strings.ReplaceAll(k, "/", "__")
}
