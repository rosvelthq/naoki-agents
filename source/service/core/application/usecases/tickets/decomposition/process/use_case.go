package process

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase].
type Config struct {
	// Model is the LLM model passed to the [output.LLMClient]. Empty
	// means "let the adapter pick its default".
	Model string
}

// UseCase runs the DECOMPOSITION agent: load parent + originating
// evaluation, prompt the LLM for a structured child plan, validate it.
// Persistence + downstream EVALUATION enqueue lives in the apply step.
//
// Failure semantics: returns (Result{}, err) for both infrastructure
// failures (LLM timeouts) and model-output validation failures
// (malformed JSON, out-of-range children). The driving worker classifies
// crash- vs non-crash-class.
type UseCase struct {
	llm         output.LLMClient
	tickets     output.TicketRepository
	evaluations output.TicketEvaluationRepository
	cfg         Config
}

var _ interfaces.UseCase[Command, Result] = (*UseCase)(nil)

func NewUseCase(
	llm output.LLMClient,
	tickets output.TicketRepository,
	evaluations output.TicketEvaluationRepository,
	cfg Config,
) *UseCase {
	return &UseCase{
		llm:         llm,
		tickets:     tickets,
		evaluations: evaluations,
		cfg:         cfg,
	}
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.JobID == "" {
		return Result{}, errors.New("processdecomposition: JobID is required")
	}
	if cmd.TicketID == "" {
		return Result{}, errors.New("processdecomposition: TicketID is required")
	}
	if cmd.EvaluationRef == "" {
		return Result{}, errors.New("processdecomposition: EvaluationRef is required")
	}

	parent, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Result{}, fmt.Errorf("get parent ticket: %w", err)
	}
	if parent == nil {
		return Result{}, fmt.Errorf("parent ticket not found: %s", cmd.TicketID)
	}

	eval, err := u.evaluations.GetByID(ctx, cmd.EvaluationRef)
	if err != nil {
		return Result{}, fmt.Errorf("get evaluation: %w", err)
	}
	if eval == nil {
		return Result{}, fmt.Errorf("evaluation not found: %s", cmd.EvaluationRef)
	}
	// Guard: the apply step should never enqueue DECOMPOSITION for a
	// non-COMPLEX evaluation, but if a stale row slips through we want
	// to fail fast with a non-crash-class error so the worker marks the
	// row Failed instead of looping.
	if eval.Verdict != ticket.VerdictComplex {
		return Result{}, fmt.Errorf("processdecomposition: evaluation %s verdict is %s, want COMPLEX",
			eval.ID, eval.Verdict)
	}

	user := buildUserPrompt(parent, eval)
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
