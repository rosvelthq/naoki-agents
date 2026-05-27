package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase].
type Config struct {
	// Model is the LLM model passed to the [output.LLMClient]. Empty
	// means "let the adapter pick its default".
	Model string
}

// UseCase runs the DECOMPOSITION agent: load parent + (legacy)
// originating evaluation, prompt the LLM for a structured child plan,
// validate it. Persistence + downstream EVALUATION enqueue lives in
// the apply step.
//
// Failure semantics: returns (Result{}, err) for both infrastructure
// failures (LLM timeouts) and model-output validation failures
// (malformed JSON, out-of-range children). The driving worker classifies
// crash- vs non-crash-class.
type UseCase struct {
	llm       output.LLMClient
	broadcast interfaces.BroadcastService
	tickets   output.TicketRepository
	cfg     Config
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

func NewUseCase(
	llm output.LLMClient,
	broadcast interfaces.BroadcastService,
	tickets output.TicketRepository,
	cfg Config,
) *UseCase {
	return &UseCase{
		llm:       llm,
		broadcast: broadcast,
		tickets:   tickets,
		cfg:     cfg,
	}
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.JobID == "" {
		return Result{}, errors.New("processdecomposition: JobID is required")
	}
	if cmd.TicketID == "" {
		return Result{}, errors.New("processdecomposition: TicketID is required")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition), Action: broadcastutil.ActionLoadingContext,
	})
	parent, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Result{}, fmt.Errorf("get parent ticket: %w", err)
	}
	if parent == nil {
		return Result{}, fmt.Errorf("parent ticket not found: %s", cmd.TicketID)
	}

	// TODO(jobs-phase): load prior evaluation summary/reasoning from
	// orc_jobs.result keyed by cmd.EvaluationRef. Until that landing,
	// proceed without prior evaluation context — the LLM still has the
	// parent ticket body.
	var eval *ticket.Evaluation

	user := buildUserPrompt(parent, eval)
	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.TicketID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition), Action: broadcastutil.ActionEnteringAgentLoop,
	})
	resp, err := u.llm.Complete(ctx, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: systemPrompt},
		{Role: output.LLMRoleUser, Content: user},
	}, output.LLMCompleteOptions{Model: u.cfg.Model})
	if err != nil {
		return Result{}, fmt.Errorf("llm: %w", err)
	}
	if strings.TrimSpace(resp.Content) == "" {
		return Result{}, errors.New("llm: empty completion")
	}

	res, err := parseDecomposition(resp.Content)
	if err != nil {
		return Result{}, err
	}
	res.JobID = cmd.JobID
	res.ParentID = parent.ID
	return res, nil
}
