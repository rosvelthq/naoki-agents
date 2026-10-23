package statekeeper

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/sessionstate"
	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const (
	temperature = 0.2
	// maxTokens leaves room for a thinking model's reasoning on top of the
	// ~300 tokens the JSON needs.
	maxTokens = 2048
)

// errRefused marks an answer the keeper will not store.
var errRefused = errors.New("refused")

// keep is one state update: read the previous state, ask the model, check
// and scrub its answer, store it, then carry it to the ticket.
func (s *service) keep(ctx context.Context, turn interfaces.SessionStateTurn) error {
	prev, err := s.latest(ctx, turn.OrganizationID, turn.ThreadID)
	if err != nil {
		return err
	}
	model := strings.TrimSpace(s.model)
	if model == "" {
		model = strings.TrimSpace(turn.Model)
	}
	if model == "" {
		return fmt.Errorf("statekeeper: no model configured")
	}
	// Like persist usage, auxiliary work belongs to the ticket plate.
	attr := llmusage.Attribution{
		OrganizationID: turn.OrganizationID,
		ProjectID:      turn.ProjectID,
		AccountID:      turn.AccountID,
		TurnKind:       llmusage.TurnKindSession,
		PlateKind:      llmusage.PlateTicket,
		PlateID:        turn.TicketID,
	}
	res, err := s.completer.Complete(ctx, s.llm, attr, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: systemPrompt},
		{Role: output.LLMRoleUser, Content: userPrompt(prev, turn)},
	}, output.LLMCompleteOptions{Model: model, Temperature: temperature, MaxTokens: maxTokens})
	if err != nil {
		return fmt.Errorf("statekeeper: model call: %w", err)
	}
	s.log.Log(domainlog.NewInfo("session state model call", domainlog.Fields(
		"ticket_id", turn.TicketID, "model", res.Usage.Model,
		"prompt_tokens", res.Usage.PromptTokens, "completion_tokens", res.Usage.CompletionTokens)))

	state, err := parseState(res.Content)
	if err != nil {
		return err
	}
	if err := s.store(ctx, turn, state); err != nil {
		return err
	}
	return s.updateTicket(ctx, turn, prev, state)
}

// latest is the thread's newest state, nil when it has none yet.
func (s *service) latest(ctx context.Context, orgID, threadID string) (*conversations.StateView, error) {
	rows, err := s.history.LatestEvents(ctx, conversations.LatestEvents{
		OrganizationID: orgID, ThreadIDs: []string{threadID}, Kind: conversations.EventState,
	})
	if err != nil {
		return nil, fmt.Errorf("statekeeper: read previous state: %w", err)
	}
	row, ok := rows[threadID]
	if !ok {
		return nil, nil
	}
	state, err := sessionstate.StateFromEvent(row)
	if err != nil {
		return nil, fmt.Errorf("statekeeper: %w", err)
	}
	return state, nil
}

func (s *service) store(ctx context.Context, turn interfaces.SessionStateTurn, state conversations.StateView) error {
	// The row may join the next turn (below); the state still names the turn
	// it summarizes, so versions and the transcript attach it to the right one.
	state.TurnID = turn.TurnID
	payload, err := conversations.NewPayload(conversations.EventView{Kind: conversations.EventState, State: &state}, nil)
	if err != nil {
		return err
	}
	// The row joins the thread's open turn, like every other row written
	// into it: it may land while the next turn runs, and a row outside any
	// turn there would end the history's cut-turn trim early (see the agent
	// loop's trimCutTurn).
	thread, err := s.history.ThreadState(ctx, conversations.GetThread{OrganizationID: turn.OrganizationID, ThreadID: turn.ThreadID})
	if err != nil {
		return fmt.Errorf("statekeeper: read thread state: %w", err)
	}
	row := conversations.NewMessage{Type: conversations.TypeEvent, Payload: payload}
	if open := thread.OpenTurnID; open != "" {
		row.TurnID = &open
	}
	if err := row.Validate(); err != nil {
		return fmt.Errorf("%w: %v", errRefused, err)
	}
	if _, err := s.history.Append(ctx, conversations.Append{
		OrganizationID: turn.OrganizationID, ThreadID: turn.ThreadID,
		Messages: []conversations.NewMessage{row},
	}); err != nil {
		return fmt.Errorf("statekeeper: store state: %w", err)
	}
	return nil
}

// updateTicket writes the summary into the ticket description and the title
// into its name, each only while the current value is still an automatic one
// (see automaticName): what a person or the agent wrote there stays.
func (s *service) updateTicket(ctx context.Context, turn interfaces.SessionStateTurn, prev *conversations.StateView, state conversations.StateView) error {
	tk, err := s.tickets.GetByID(ctx, turn.TicketID)
	if err != nil {
		return fmt.Errorf("statekeeper: load ticket: %w", err)
	}
	if tk == nil {
		return nil
	}
	if tk.OrganizationID != "" && tk.OrganizationID != turn.OrganizationID {
		return fmt.Errorf("statekeeper: ticket %s is not in organization %s", turn.TicketID, turn.OrganizationID)
	}
	var prevTitle, prevSummary string
	if prev != nil {
		prevTitle, prevSummary = prev.Title, prev.Summary
	}
	opening := lazyOpening(func() string { return sessionstate.OpeningMessage(ctx, s.history, turn.OrganizationID, turn.ThreadID) })

	changed := false
	if state.Title != "" && tk.Name != state.Title && sessionstate.AutomaticName(tk.Name, prevTitle, opening) {
		tk.Name = state.Title
		changed = true
	}
	if tk.Description != state.Summary && sessionstate.AutomaticDescription(tk.Description, prevSummary, opening) {
		tk.Description = state.Summary
		changed = true
	}
	if !changed {
		return nil
	}
	tk.UpdatedAt = s.now()
	if err := s.tickets.Update(ctx, *tk); err != nil {
		return fmt.Errorf("statekeeper: update ticket: %w", err)
	}
	return nil
}

// lazyOpening reads the opening message at most once, and only when a name
// or description is not already decided without it.
func lazyOpening(load func() string) func() string {
	var (
		done bool
		text string
	)
	return func() string {
		if !done {
			text, done = load(), true
		}
		return text
	}
}
