package createrelation_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/createrelation"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type stubAnalyzer struct {
	applied []dependencyanalyzer.DetectedBlocker
}

func (s *stubAnalyzer) AnalyzeDependencies(context.Context, string) (dependencyanalyzer.AnalyzeResult, error) {
	return dependencyanalyzer.AnalyzeResult{}, nil
}
func (s *stubAnalyzer) ApplyBlocker(_ context.Context, _ string, _ string, b dependencyanalyzer.DetectedBlocker) error {
	s.applied = append(s.applied, b)
	return nil
}
func (s *stubAnalyzer) ApplySuggestions(context.Context, string, string, string, []dependencyanalyzer.DetectedBlocker) error {
	return nil
}
func (s *stubAnalyzer) BeforeMoveToInProgress(context.Context, string, string) error { return nil }
func (s *stubAnalyzer) WireOnStart(context.Context, string, string, string) error     { return nil }
func (s *stubAnalyzer) PreflightCheck(context.Context, string, string, string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}
func (s *stubAnalyzer) PostPublishCheck(context.Context, string, string, string, []string) (*dependencyanalyzer.DetectedBlocker, error) {
	return nil, nil
}

func seedHost(t *testing.T, analyzer dependencyanalyzer.Service) naokihost.EvalHost {
	t.Helper()
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1", ProjectID: "proj-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			switch id {
			case "primary", "blocker", "child", "parent":
				return &ticket.Ticket{ID: id, TicketTrackerID: "trk-1", Status: ticket.StatusToDo}, nil
			default:
				return nil, nil
			}
		},
		ListRelationsFn: func(context.Context, string, int, int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
		AddRelationFn: func(_ context.Context, rel ticket.Relation) (string, error) {
			if rel.Type != ticket.RelationChildOf {
				t.Fatalf("unexpected relation type %s", rel.Type)
			}
			return "rel-child", nil
		},
	}
	scope := ticketcontext.JobScope{OrganizationID: "org-1", ProjectID: "proj-1", PrimaryTicketID: "primary"}
	return naoki.NewEvalHost(scope, ticketcontext.Repos{Tickets: tickets, Trackers: trackers, Log: output.Discard}, naoki.EvalDeps{
		DependencyAnalyzer: analyzer,
	})
}

func TestRun_BLOCKED_BY_PrimaryDependent(t *testing.T) {
	analyzer := &stubAnalyzer{}
	host := seedHost(t, analyzer)
	raw, _ := json.Marshal(map[string]string{
		"from_ticket_id": "primary",
		"to_ticket_id":   "blocker",
		"type":           "BLOCKED_BY",
		"reason":         "scaffold must land first",
	})
	res, err := createrelation.Run(context.Background(), host, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(analyzer.applied) != 1 {
		t.Fatalf("applied = %d", len(analyzer.applied))
	}
	if analyzer.applied[0].BlockerTicketID != "blocker" {
		t.Fatalf("blocker = %q", analyzer.applied[0].BlockerTicketID)
	}
	if res.Content == "" {
		t.Fatal("expected content")
	}
}

func TestRun_CHILD_OF(t *testing.T) {
	analyzer := &stubAnalyzer{}
	host := seedHost(t, analyzer)
	raw, _ := json.Marshal(map[string]string{
		"from_ticket_id": "child",
		"to_ticket_id":   "parent",
		"type":           "CHILD_OF",
		"reason":         "decomposition parent",
	})
	res, err := createrelation.Run(context.Background(), host, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(analyzer.applied) != 0 {
		t.Fatalf("ApplyBlocker called for CHILD_OF")
	}
	if res.Content == "" {
		t.Fatal("expected content")
	}
}

func TestRun_RequiresPrimaryAnchor(t *testing.T) {
	analyzer := &stubAnalyzer{}
	host := seedHost(t, analyzer)
	raw, _ := json.Marshal(map[string]string{
		"from_ticket_id": "blocker",
		"to_ticket_id":   "child",
		"type":           "BLOCKED_BY",
		"reason":         "nope",
	})
	res, err := createrelation.Run(context.Background(), host, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "primary ticket") {
		t.Fatalf("content = %q", res.Content)
	}
}

func TestRun_InaccessiblePeer(t *testing.T) {
	analyzer := &stubAnalyzer{}
	host := seedHost(t, analyzer)
	raw, _ := json.Marshal(map[string]string{
		"from_ticket_id": "primary",
		"to_ticket_id":   "other-org",
		"type":           "BLOCKED_BY",
		"reason":         "x",
	})
	res, err := createrelation.Run(context.Background(), host, raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != ticketcontext.InaccessibleMessage {
		t.Fatalf("content = %q", res.Content)
	}
}
