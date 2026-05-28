// Package process runs the LLM-backed code review for a CODE_REVIEW job.
// It fetches the PR diff, asks the model to classify findings, computes a
// confidence score, and derives a verdict.
//
// VCS routing (installation, repo, PR number) comes directly from the job
// payload — no workspace-outcome or repository lookups are needed. Ticket
// context is fetched only when TicketID is non-empty (absent for webhook-
// triggered reviews).
//
// Dependency chain:
//
//	VCSProviderRegistry.ForInstallation(installationID)
//	  → VCSProvider
//	VCSProvider.ListPRFiles(owner, repo, prNumber)
//	  → []PRFile{Filename, Patch}
//	[if TicketID != ""] TicketRepository.GetByID(ticketID)
//	  → Ticket{Name, Description}
//	LLMClient.Complete(systemPrompt, userPrompt)
//	  → raw JSON → ReviewOutput
//	computeScore(output) → int
//	deriveVerdict(score, threshold) → Verdict
package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	ticketloop "naokiagents/service/core/application/utilities/agentloop/ticketloop"
	virtualgiveup "naokiagents/service/core/application/utilities/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/webfetch"
	"naokiagents/service/core/application/utilities/tools/namespaces/web/websearch"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// Config tunes the process use case.
type Config struct {
	// Model is the LLM model identifier passed to LLMClient.Complete.
	Model string

	// Threshold is the minimum score (inclusive) for an APPROVE verdict.
	// Default 70.
	Threshold int
}

func (c Config) threshold() int {
	if c.Threshold == 0 {
		return 70
	}
	return c.Threshold
}

// UseCase orchestrates the code-review process step.
type UseCase struct {
	vcs        output.VCSProviderRegistry
	tickets    output.TicketRepository
	trackers output.TicketTrackerRepository
	ticketMove    ticketmove.TicketMoveService
	loop     agentloopsvc.AgentLoop
	broadcast interfaces.BroadcastService
	llm       output.LLMClient
	webSearch output.WebSearchProvider
	webFetch  output.WebFetchProvider
	cfg       Config
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

func NewUseCase(
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		vcs: vcs, tickets: tickets, trackers: trackers, ticketMove: ticketMove,
		loop: loop, broadcast: broadcast, llm: llm,
		webSearch: webSearch, webFetch: webFetch, cfg: cfg,
	}
}

// Execute runs the full process chain and returns a scored, verdicted Result.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	owner, repoName, err := splitFullName(cmd.RepoFullName)
	if err != nil {
		return Result{}, err
	}

	provider, err := u.vcs.ForInstallation(ctx, cmd.InstallationID)
	if err != nil {
		return Result{}, fmt.Errorf("resolve vcs provider for installation %s: %w", cmd.InstallationID, err)
	}

	var ticketName, ticketDesc string
	if cmd.TicketID != "" {
		t, err := u.tickets.GetByID(ctx, cmd.TicketID)
		if err != nil {
			return Result{}, fmt.Errorf("get ticket %s: %w", cmd.TicketID, err)
		}
		if t != nil {
			ticketName = t.Name
			ticketDesc = t.Description
			if u.ticketMove != nil {
				tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
				if err != nil {
					return Result{}, fmt.Errorf("get tracker: %w", err)
				}
				if tracker == nil {
					return Result{}, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
				}
				reviewing := ticket.AgenticReviewing
				if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, cmd.TicketID, ticket.MoveCommand{
					Status:    ticket.StatusInReview,
					Substatus: string(ticket.StatusInReview),
					Agentic:   &reviewing,
					Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindCodeReview)},
					Reason:    "code review job started",
				}); err != nil {
					return Result{}, fmt.Errorf("ticket %s: move reviewing: %w", cmd.TicketID, err)
				}
			}
		}
	}

	if u.loop == nil {
		return Result{}, errors.New("agent loop is not configured")
	}
	if cmd.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview), Action: broadcastutil.ActionLoadingPullRequest,
		})
	}
	cache := &prFilesCache{
		provider: provider,
		owner:    owner,
		repo:     repoName,
		prNumber: cmd.PRNumber,
	}
	state := &reviewSubmitState{}
	if cmd.TicketID != "" {
		_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
			TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindCodeReview), Action: broadcastutil.ActionEnteringAgentLoop,
		})
	}
	var ticketIDs []string
	if cmd.TicketID != "" {
		ticketIDs = []string{cmd.TicketID}
	}
	loopEvents := ticketloop.BroadcastRunEvents(u.broadcast, ticketIDs, cmd.JobID, string(job.KindCodeReview))
	loopResult, err := u.loop.Run(ctx, agentloopsvc.RunInput{
		Conversation: agentloopsvc.Conversation{
			{Role: output.LLMRoleSystem, Content: systemPrompt},
			{Role: output.LLMRoleUser, Content: buildLoopPrompt(ticketName, ticketDesc, cmd.RepoFullName, cmd.PRNumber)},
		},
		Tools: []agentloopsvc.Tool{
			newListPRFilesTool(cache),
			newReadPRPatchTool(cache),
			newSubmitReviewTool(state),
			websearch.New(u.webSearch),
			webfetch.New(u.webFetch),
			virtualgiveup.New(),
		},
		LLMClient: u.llm,
		Events:    &loopEvents,
	})
	if err != nil {
		return Result{}, fmt.Errorf("llm loop: %w", err)
	}
	if loopResult.StopReason != agentloopsvc.StopDone {
		return Result{}, fmt.Errorf("code review loop stopped with %s: %s", loopResult.StopReason, strings.TrimSpace(loopResult.FinalMessage))
	}
	if !state.set {
		return Result{}, errors.New("code review loop completed without submit_review")
	}

	score := computeScore(state.output)
	verdict := deriveVerdict(score, u.cfg.threshold())

	return Result{
		TicketID:       cmd.TicketID,
		AttemptID:      cmd.AttemptID,
		PRNumber:       cmd.PRNumber,
		RepoKey:        cmd.RepoFullName,
		InstallationID: cmd.InstallationID,
		Output:         state.output,
		Score:          score,
		Verdict:        verdict,
	}, nil
}

type prFilesCache struct {
	mu       sync.Mutex
	provider output.VCSProvider
	owner    string
	repo     string
	prNumber int
	loaded   bool
	files    []vcs.PRFile
	err      error
}

func (c *prFilesCache) Files(ctx context.Context) ([]vcs.PRFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded {
		return c.files, c.err
	}
	c.files, c.err = c.provider.ListPRFiles(ctx, c.owner, c.repo, c.prNumber)
	c.loaded = true
	return c.files, c.err
}

type listPRFilesTool struct{ cache *prFilesCache }

func newListPRFilesTool(cache *prFilesCache) *listPRFilesTool { return &listPRFilesTool{cache: cache} }

func (*listPRFilesTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "list_pr_files",
		Description: "List changed files in the PR with metadata.",
		Schema:      json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
	}
}

func (*listPRFilesTool) ToHumanString(_ output.LLMToolCall) string {
	return "list_pr_files"
}

func (t *listPRFilesTool) Execute(ctx context.Context, _ output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	files, err := t.cache.Files(ctx)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("list_pr_files error: %v", err)}, nil
	}
	type item struct {
		Filename string `json:"filename"`
		Status   string `json:"status"`
		HasPatch bool   `json:"has_patch"`
	}
	out := make([]item, 0, len(files))
	for _, f := range files {
		out = append(out, item{
			Filename: f.Filename,
			Status:   string(f.Status),
			HasPatch: strings.TrimSpace(f.Patch) != "",
		})
	}
	raw, _ := json.Marshal(out)
	return agentloopsvc.ToolOutput{Content: string(raw)}, nil
}

type readPRPatchTool struct{ cache *prFilesCache }

func newReadPRPatchTool(cache *prFilesCache) *readPRPatchTool { return &readPRPatchTool{cache: cache} }

func (*readPRPatchTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "read_pr_patch",
		Description: "Read unified diff patch for one PR file.",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{"filename":{"type":"string"}},
			"required":["filename"],
			"additionalProperties":false
		}`),
	}
}

func (*readPRPatchTool) ToHumanString(call output.LLMToolCall) string {
	var args struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return "read_pr_patch"
	}
	if base := filepath.Base(strings.TrimSpace(args.Filename)); base != "" && base != "." {
		return "read_pr_patch: " + base
	}
	return "read_pr_patch"
}

func (t *readPRPatchTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var args struct {
		Filename string `json:"filename"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil || strings.TrimSpace(args.Filename) == "" {
		return agentloopsvc.ToolOutput{Content: "read_pr_patch: missing filename"}, nil
	}
	files, err := t.cache.Files(ctx)
	if err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("read_pr_patch error: %v", err)}, nil
	}
	for _, f := range files {
		if f.Filename == args.Filename {
			raw, _ := json.Marshal(struct {
				Filename string `json:"filename"`
				Status   string `json:"status"`
				Patch    string `json:"patch"`
			}{Filename: f.Filename, Status: string(f.Status), Patch: f.Patch})
			return agentloopsvc.ToolOutput{Content: string(raw)}, nil
		}
	}
	return agentloopsvc.ToolOutput{Content: fmt.Sprintf("read_pr_patch: file %q not found", args.Filename)}, nil
}

type reviewSubmitState struct {
	set    bool
	output ReviewOutput
}

type submitReviewTool struct{ state *reviewSubmitState }

func newSubmitReviewTool(state *reviewSubmitState) *submitReviewTool {
	return &submitReviewTool{state: state}
}

func (*submitReviewTool) Schema() output.ToolSchema {
	return output.ToolSchema{
		Name:        "submit_review",
		Description: "Submit final code review output JSON.",
		Schema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"findings":{"type":"array"},
				"lines_added":{"type":"integer"},
				"lines_removed":{"type":"integer"},
				"has_tests":{"type":"boolean"},
				"summary":{"type":"string"}
			},
			"required":["findings","lines_added","lines_removed","has_tests","summary"],
			"additionalProperties":false
		}`),
	}
}

func (*submitReviewTool) ToHumanString(_ output.LLMToolCall) string {
	return "submit_review"
}

func (t *submitReviewTool) Execute(_ context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	var out ReviewOutput
	if err := json.Unmarshal(call.Arguments, &out); err != nil {
		return agentloopsvc.ToolOutput{Content: fmt.Sprintf("invalid submit_review payload: %v", err)}, nil
	}
	if strings.TrimSpace(out.Summary) == "" {
		return agentloopsvc.ToolOutput{Content: "submit_review: summary is required"}, nil
	}
	t.state.output = out
	t.state.set = true
	encoded, _ := json.Marshal(out)
	return agentloopsvc.ToolOutput{
		Content:    string(encoded),
		Abort:      true,
		StopReason: agentloopsvc.StopDone,
	}, nil
}

// computeScore derives a 0–100 confidence score from the review output.
// Starting score: 100. Permissive calibration — keeps the agent iterating.
func computeScore(o ReviewOutput) int {
	score := 100
	if o.LinesAdded > 500 {
		score -= 5
	}
	if o.LinesRemoved > 500 {
		score -= 3
	}
	for _, f := range o.Findings {
		switch f.Kind {
		case codereview.FindingCritical:
			score -= 15
		case codereview.FindingImprovement:
			score -= 5
		}
	}
	if !o.HasTests && hasBehaviouralChange(o) {
		score -= 5
	}
	if score < 0 {
		return 0
	}
	if score > 100 {
		return 100
	}
	return score
}

// hasBehaviouralChange is a heuristic: any CRITICAL or IMPROVEMENT finding
// implies the diff changes observable behaviour. If there are none, we trust
// HasTests alone — pure refactors often touch no test files.
func hasBehaviouralChange(o ReviewOutput) bool {
	for _, f := range o.Findings {
		if f.Kind == codereview.FindingCritical || f.Kind == codereview.FindingImprovement {
			return true
		}
	}
	return o.LinesAdded > 20
}

func deriveVerdict(score, threshold int) codereview.Verdict {
	if score >= threshold {
		return codereview.VerdictApprove
	}
	return codereview.VerdictReject
}

func splitFullName(full string) (owner, name string, err error) {
	for i := 0; i < len(full); i++ {
		if full[i] == '/' {
			if i == 0 || i == len(full)-1 {
				return "", "", fmt.Errorf("invalid full name %q (want owner/name)", full)
			}
			return full[:i], full[i+1:], nil
		}
	}
	return "", "", fmt.Errorf("invalid full name %q (want owner/name)", strings.TrimSpace(full))
}

