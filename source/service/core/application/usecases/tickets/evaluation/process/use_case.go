package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/workspace/bootstrap"
	"naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	virtualgiveup "naokiagents/service/core/application/utilities/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase]. It is injected once
// at bootstrap and shared across every Execute call.
type Config struct {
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
//  2. Spin up one container per repo with an ephemeral workspace.
//  3. Ensure the VCS tool (git) is installed; clone the repo.
//  4. Run ONE LLM call across all inventories — a single agent reasons
//     over the whole project, not one per repo.
//  5. Parse the structured response into per-ticket evaluations.
//
// Failure semantics: all-or-none. Any error inside any step returns
// (Result{}, err) and the worker classifies it (crash → retry, tool → terminal).
type UseCase struct {
	runtime       output.ContainerRuntime
	vcs           output.VCSProviderRegistry
	loop          agentloopsvc.AgentLoop
	llm           output.LLMClient
	webSearch     output.WebSearchProvider
	webFetch      output.WebFetchProvider
	tickets       output.TicketRepository
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	cfg           Config
	now           func() time.Time
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

func NewUseCase(
	runtime output.ContainerRuntime,
	vcs output.VCSProviderRegistry,
	loop agentloopsvc.AgentLoop,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	cfg Config,
) *UseCase {
	return &UseCase{
		runtime:       runtime,
		vcs:           vcs,
		loop:          loop,
		llm:           llm,
		webSearch:     webSearch,
		webFetch:      webFetch,
		tickets:       tickets,
		trackers:      trackers,
		links:         links,
		installations: installations,
		cfg:           cfg.withDefaults(),
		now:           time.Now,
	}
}

// Execute is the entry point. See type doc for the pipeline.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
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

	topo, err := resolveTopology(ctx, primary, u.trackers, u.links, u.installations)
	if err != nil {
		return Result{}, err
	}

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

// prepareSandboxes starts one container per repo, ensures git is installed
// (NAOKIFILE_EVALUATION pattern: Install Git → Clone the repository), clones
// the repo, runs the inventory script, and returns the gathered inventories.
// The returned cleanup func always stops and removes containers — call via defer.
func (u *UseCase) prepareSandboxes(ctx context.Context, jobID string, repos []ResolvedRepo) (
	[]repoInventory, func(), error,
) {
	var (
		invs         []repoInventory
		openSessions []*bootstrap.Session
	)
	wsBoot := bootstrap.NewUseCase(u.runtime)
	wsRun := posix_shell_steps.NewUseCase(u.runtime)
	cleanup := func() {
		for _, s := range openSessions {
			_ = s.Close()
		}
	}

	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return nil, cleanup, err
		}

		provider, err := u.vcs.ForInstallation(ctx, repo.InstallationID)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: resolve provider: %w", repo.Key(), err)
		}
		cloneURL, err := provider.InstallationCloneURL(ctx, repo.Owner, repo.Name)
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: mint clone url: %w", repo.Key(), err)
		}

		wsBootOut, err := wsBoot.Execute(ctx, bootstrap.Command{
			Image:       u.cfg.EvalImage,
			ReadOnly:    false,
			Env:         map[string]string{"GIT_TERMINAL_PROMPT": "0"},
			NetworkMode: output.NetworkBridge,
			JobID:       jobID,
			ResourceLimits: output.ResourceLimits{
				CPUCores:      u.cfg.CPUCores,
				MemoryBytes:   u.cfg.MemoryBytes,
				DiskSizeBytes: u.cfg.DiskSizeBytes,
			},
			Labels: map[string]string{
				"naoki.job_id":   jobID,
				"naoki.repo_key": repo.Key(),
				"naoki.phase":    "evaluation",
			},
			StopTimeout: 5 * time.Second,
		})
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: workspace bootstrap: %w", repo.Key(), err)
		}
		sess := wsBootOut.Session
		openSessions = append(openSessions, sess)

		// Ensure the VCS tool is present before cloning. Mirrors the
		// NAOKIFILE_EVALUATION "Install Git" step: checks first, installs
		// via the OS package manager only when missing.
		if err := ensureVCSToolInstalled(ctx, u.runtime, sess.ContainerID()); err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: %w", repo.Key(), err)
		}

		// Clone inside the container. The token-bearing URL is passed only as
		// an exec argument and is never stored in container config or labels.
		cloneRes, err := u.runtime.Exec(ctx, sess.ContainerID(),
			[]string{"git", "clone", "--depth=1", "--branch", repo.DefaultBranch, cloneURL, "/workspace"},
			"/")
		if err != nil {
			return nil, cleanup, fmt.Errorf("repo %s: clone exec: %w", repo.Key(), err)
		}
		if cloneRes.ExitCode != 0 {
			return nil, cleanup, fmt.Errorf("repo %s: clone exit %d: %s",
				repo.Key(), cloneRes.ExitCode, strings.TrimSpace(cloneRes.Stderr))
		}

		stepOut, runErr := wsRun.Execute(ctx, posix_shell_steps.Command{
			ContainerID: sess.ContainerID(),
			WorkingDir:  sess.ExecWorkingDir(),
			Steps:       []naokifile.Step{{Run: evalScript}},
		})
		if runErr != nil {
			return nil, cleanup, fmt.Errorf("repo %s: inventory: %w", repo.Key(), runErr)
		}
		if stepOut.ExitCode != 0 {
			return nil, cleanup, fmt.Errorf("repo %s: inventory exit %d: %s",
				repo.Key(), stepOut.ExitCode, strings.TrimSpace(stepOut.LastStderr))
		}
		invOut := stepOut.CombinedStdout
		invs = append(invs, repoInventory{Repo: repo, Inventory: invOut})
	}
	return invs, cleanup, nil
}

// ensureVCSToolInstalled checks whether git is present inside the container
// and installs it via the OS package manager when missing. Covers the major
// Linux distributions (Alpine apk, Debian/Ubuntu apt-get, Fedora dnf, etc.).
// Idempotent: exits immediately when git is already available.
func ensureVCSToolInstalled(ctx context.Context, rt output.ContainerRuntime, containerID string) error {
	res, err := rt.Exec(ctx, containerID, []string{"/bin/sh", "-c", vcsInstallScript}, "/")
	if err != nil {
		return fmt.Errorf("ensure vcs tool: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("ensure vcs tool exit %d: %s", res.ExitCode, strings.TrimSpace(res.Stderr))
	}
	return nil
}

// vcsInstallScript checks for git and installs it when missing. The check
// short-circuits immediately when git is already present so repeated calls
// on an already-configured image are a no-op.
const vcsInstallScript = `set -e
if command -v git >/dev/null 2>&1; then exit 0; fi
if command -v apk >/dev/null 2>&1; then apk add --no-cache git
elif command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq --no-install-recommends git && rm -rf /var/lib/apt/lists/*
elif command -v dnf >/dev/null 2>&1; then dnf install -y -q git
elif command -v yum >/dev/null 2>&1; then yum install -y -q git
elif command -v zypper >/dev/null 2>&1; then zypper -n install git
elif command -v pacman >/dev/null 2>&1; then pacman -Sy --noconfirm git
else echo "naoki: no supported package manager (apk/apt-get/dnf/yum/zypper/pacman)" >&2; exit 1
fi`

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
	if u.loop == nil {
		return nil, errors.New("agent loop is not configured")
	}
	loopRes, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: systemPrompt},
			{Role: output.LLMRoleUser, Content: user},
		},
		Tools: []agentloopsvc.Tool{
			newSubmitEvaluationTool(expectedTickets),
			websearch.New(u.webSearch),
			webfetch.New(u.webFetch),
			virtualgiveup.New(),
		},
		LLMClient: u.llm,
	})
	if err != nil {
		return nil, fmt.Errorf("llm: %w", err)
	}
	if loopRes.StopReason != agentloopsvc.StopDone {
		return nil, fmt.Errorf("evaluation loop stopped with %s: %s", loopRes.StopReason, strings.TrimSpace(loopRes.FinalMessage))
	}
	if strings.TrimSpace(loopRes.FinalMessage) == "" {
		return nil, errors.New("llm: empty completion")
	}
	evals, err := parseEvaluation(loopRes.FinalMessage, expectedTickets)
	if err != nil {
		return nil, err
	}
	return evals, nil
}

type submitEvaluationTool struct {
	expectedTickets []string
}

func newSubmitEvaluationTool(expectedTickets []string) *submitEvaluationTool {
	cp := make([]string, len(expectedTickets))
	copy(cp, expectedTickets)
	return &submitEvaluationTool{expectedTickets: cp}
}

func (*submitEvaluationTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "submit_evaluation",
		Description: "Submit final evaluation JSON with tickets[].",
		Schema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"tickets": {
					"type": "array",
					"items": {
						"type": "object",
						"properties": {
							"ticket_id": {"type": "string"},
							"complexity": {"type": "string", "enum": ["SIMPLE", "STANDARD", "COMPLEX"]},
							"confidence": {"type": "integer", "minimum": 0, "maximum": 100},
							"summary": {"type": "string"},
							"reasoning": {"type": "string"}
						},
						"required": ["ticket_id", "complexity", "confidence", "summary", "reasoning"],
						"additionalProperties": false
					}
				}
			},
			"required": ["tickets"],
			"additionalProperties": false
		}`),
	}
}

func (t *submitEvaluationTool) Execute(_ context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	body := strings.TrimSpace(string(call.Arguments))
	if body == "" || body == "null" {
		body = "{}"
	}
	if _, err := parseEvaluation(body, t.expectedTickets); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid evaluation payload: %v", err)}, nil
	}
	return agentloopsvc.ToolOutput{
		Content:    body,
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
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

// systemPrompt frames the evaluation task for the shared agent loop.
const systemPrompt = `You are Naoki, an agent evaluating a code repository.
Given the ticket and the repositories listed below, decide:
1. The complexity tier the work requires (SIMPLE, STANDARD, or COMPLEX).
2. Your confidence (0..100) that you understand the request well enough
   to proceed without further clarification.
3. A short, concrete plan summary that a downstream implementation agent
   could act on.
When ready, call submit_evaluation with the exact JSON shape requested by the user message.
Do not answer with plain text.`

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
