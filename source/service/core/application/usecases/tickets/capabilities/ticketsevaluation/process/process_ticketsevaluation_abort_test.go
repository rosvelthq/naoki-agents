package process

import (
	"context"
	"errors"
	"testing"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type stubTicketMove struct {
	moves []ticket.MoveCommand
}

func (s *stubTicketMove) Move(_ context.Context, _ string, m ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	s.moves = append(s.moves, m)
	return &ticketmove.MoveResult{}, nil
}

func TestClearEvaluatingOnFailure_retriesKeepEvaluating(t *testing.T) {
	move := &stubTicketMove{}
	u := &UseCase{ticketMove: move}
	u.ClearEvaluatingOnFailure(context.Background(), "t-1", 1, 3, output.ErrInfrastructure)
	if len(move.moves) != 0 {
		t.Fatalf("expected no move while retries remain, got %d", len(move.moves))
	}
}

func TestClearEvaluatingOnFailure_terminalClearsAgentic(t *testing.T) {
	move := &stubTicketMove{}
	u := &UseCase{ticketMove: move}
	u.ClearEvaluatingOnFailure(context.Background(), "t-1", 3, 3, output.ErrInfrastructure)
	if len(move.moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(move.moves))
	}
	if move.moves[0].Agentic == nil || *move.moves[0].Agentic != "" {
		t.Fatalf("agentic = %v, want cleared", move.moves[0].Agentic)
	}
}

func TestClearEvaluatingOnFailure_applyErrorClearsAgentic(t *testing.T) {
	move := &stubTicketMove{}
	u := &UseCase{ticketMove: move}
	u.ClearEvaluatingOnFailure(context.Background(), "t-1", 1, 3, errors.New("apply failed"))
	if len(move.moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(move.moves))
	}
}
