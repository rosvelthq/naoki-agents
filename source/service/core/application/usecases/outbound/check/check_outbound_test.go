package check_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/outbound/check"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

type fakePlanner struct {
	plan output.OutboundPlan
	err  error
}

func (f *fakePlanner) Plan(_ context.Context, _ outbound.Scope) (output.OutboundPlan, error) {
	return f.plan, f.err
}

type fakeNotifier struct {
	scope    outbound.Scope
	template outbound.Template
	payload  outbound.Payload
	err      error
}

func (f *fakeNotifier) Execute(_ context.Context, scope outbound.Scope, template outbound.Template, payload outbound.Payload) error {
	f.scope = scope
	f.template = template
	f.payload = payload
	return f.err
}

func ticketScope() outbound.Scope {
	return outbound.Scope{Kind: outbound.ScopeTicket, Value: "ticket-1"}
}

func TestExecute_Success(t *testing.T) {
	notifier := &fakeNotifier{}
	planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
		outbound.ScopeTicket: &fakePlanner{
			plan: output.OutboundPlan{
				Template: outbound.TemplateReviewRequested,
				Payload:  outbound.Payload{"ticket_id": "ticket-1"},
			},
		},
	}
	uc := check.NewUseCase(notifier, planners)

	resp, err := uc.Execute(context.Background(), check.Command{Scope: ticketScope()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusSucceeded {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusSucceeded)
	}
	if notifier.template != outbound.TemplateReviewRequested {
		t.Errorf("template = %q", notifier.template)
	}
}

func TestExecute_MissingScope(t *testing.T) {
	uc := check.NewUseCase(&fakeNotifier{}, nil)

	resp, err := uc.Execute(context.Background(), check.Command{Scope: outbound.Scope{Kind: outbound.ScopeTicket}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusUnworkable {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusUnworkable)
	}
}

func TestExecute_UnsupportedScopeKind(t *testing.T) {
	uc := check.NewUseCase(&fakeNotifier{}, map[outbound.ScopeKind]output.OutboundScopePlanner{})

	resp, err := uc.Execute(context.Background(), check.Command{
		Scope: outbound.Scope{Kind: "UNKNOWN", Value: "x"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusUnworkable {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusUnworkable)
	}
}

func TestExecute_StalePlan(t *testing.T) {
	planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
		outbound.ScopeTicket: &fakePlanner{plan: output.OutboundPlan{Stale: true}},
	}
	uc := check.NewUseCase(&fakeNotifier{}, planners)

	resp, err := uc.Execute(context.Background(), check.Command{Scope: ticketScope()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusSucceeded {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusSucceeded)
	}
	if resp.Note == "" {
		t.Fatal("expected stale note")
	}
}

func TestExecute_PlanError(t *testing.T) {
	planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
		outbound.ScopeTicket: &fakePlanner{err: errors.New("db down")},
	}
	uc := check.NewUseCase(&fakeNotifier{}, planners)

	_, err := uc.Execute(context.Background(), check.Command{Scope: ticketScope()})
	if err == nil {
		t.Fatal("expected plan error")
	}
}

func TestExecute_NotifyError(t *testing.T) {
	planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
		outbound.ScopeTicket: &fakePlanner{
			plan: output.OutboundPlan{Template: outbound.TemplateReviewRequested},
		},
	}
	uc := check.NewUseCase(&fakeNotifier{err: errors.New("smtp down")}, planners)

	_, err := uc.Execute(context.Background(), check.Command{Scope: ticketScope()})
	if err == nil {
		t.Fatal("expected notify error")
	}
}
