package createrelation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	deplib "naokiagents/service/core/application/services/dependencyanalyzer/library"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteVirtual(ctx, call, func(ctx context.Context, _ unit.Executor, raw json.RawMessage) (core.Result, error) {
		return Run(ctx, t.host, raw)
	})
}

func Run(ctx context.Context, host naokihost.EvalHost, raw json.RawMessage) (core.Result, error) {
	var a struct {
		FromTicketID string `json:"from_ticket_id"`
		ToTicketID   string `json:"to_ticket_id"`
		Type         string `json:"type"`
		Reason       string `json:"reason"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	a.FromTicketID = strings.TrimSpace(a.FromTicketID)
	a.ToTicketID = strings.TrimSpace(a.ToTicketID)
	a.Type = strings.TrimSpace(strings.ToUpper(a.Type))
	a.Reason = strings.TrimSpace(a.Reason)
	if a.FromTicketID == "" || a.ToTicketID == "" {
		return core.Feedback("%s: from_ticket_id and to_ticket_id are required", Name)
	}
	if a.FromTicketID == a.ToTicketID {
		return core.Feedback("%s: from_ticket_id and to_ticket_id must differ", Name)
	}
	if a.Reason == "" {
		return core.Feedback("%s: reason is required", Name)
	}

	scope, err := ticketcontext.ScopeFromHost(host)
	if err != nil {
		return core.Result{}, err
	}
	primaryTicketID, ok := host.PrimaryTicketID()
	if !ok {
		return core.Feedback("%s: primary ticket required", Name)
	}
	if a.FromTicketID != primaryTicketID && a.ToTicketID != primaryTicketID {
		return core.Feedback("%s: at least one ticket must be the job primary ticket %s", Name, primaryTicketID)
	}

	repos := host.Repos()
	if repos.Tickets == nil || repos.Trackers == nil {
		return core.Result{}, fmt.Errorf("%s: ticket repositories not configured", Name)
	}

	_, projFrom, err := ticketcontext.ResolveTicket(ctx, repos, scope, a.FromTicketID)
	if err != nil {
		if errors.Is(err, ticketcontext.ErrInaccessible) {
			return core.Result{Content: ticketcontext.InaccessibleMessage}, nil
		}
		return core.Result{}, err
	}
	_, projTo, err := ticketcontext.ResolveTicket(ctx, repos, scope, a.ToTicketID)
	if err != nil {
		if errors.Is(err, ticketcontext.ErrInaccessible) {
			return core.Result{Content: ticketcontext.InaccessibleMessage}, nil
		}
		return core.Result{}, err
	}
	if projFrom != projTo {
		return core.Feedback("%s: both tickets must belong to the same project", Name)
	}

	relType := ticket.RelationType(a.Type)
	switch relType {
	case ticket.RelationBlockedBy, ticket.RelationChildOf:
	default:
		return core.Feedback("%s: type must be BLOCKED_BY or CHILD_OF", Name)
	}

	if relType == ticket.RelationBlockedBy {
		rels, err := collectBlockedByRelations(ctx, repos.Tickets, a.FromTicketID, a.ToTicketID)
		if err != nil {
			return core.Result{}, err
		}
		if deplib.WouldCreateCycle(rels, a.FromTicketID, a.ToTicketID) {
			return core.Feedback("%s: BLOCKED_BY would create a cycle", Name)
		}
	}

	switch relType {
	case ticket.RelationBlockedBy:
		analyzer := host.DependencyAnalyzer()
		if analyzer == nil {
			return core.Result{}, fmt.Errorf("%s: dependency analyzer not configured", Name)
		}
		blocker := dependencyanalyzer.DetectedBlocker{
			DependentTicketID: a.FromTicketID,
			BlockerTicketID:   a.ToTicketID,
			Confidence:        1,
			Kind:              dependencyanalyzer.BlockerKindTextualReference,
			Reason:            a.Reason,
		}
		if err := analyzer.ApplyBlocker(ctx, a.FromTicketID, blocker); err != nil {
			if errors.Is(err, dependencyanalyzer.ErrCycleDetected) {
				return core.Feedback("%s: BLOCKED_BY would create a cycle", Name)
			}
			return core.Result{}, fmt.Errorf("%s: apply blocker: %w", Name, err)
		}
		return core.Result{Content: fmt.Sprintf("Created BLOCKED_BY relation: %s blocked by %s (%s)", a.FromTicketID, a.ToTicketID, a.Reason)}, nil

	case ticket.RelationChildOf:
		id, err := repos.Tickets.AddRelation(ctx, ticket.Relation{
			FromTicketID: a.FromTicketID,
			ToTicketID:   a.ToTicketID,
			Type:         ticket.RelationChildOf,
		})
		if err != nil {
			return core.Result{}, fmt.Errorf("%s: add relation: %w", Name, err)
		}
		return core.Result{Content: fmt.Sprintf("Created CHILD_OF relation %s (child %s → parent %s)", id, a.FromTicketID, a.ToTicketID)}, nil
	default:
		return core.Feedback("%s: unsupported relation type", Name)
	}
}

func collectBlockedByRelations(ctx context.Context, tickets output.TicketRepository, fromID, toID string) ([]ticket.Relation, error) {
	seen := map[string]struct{}{}
	var out []ticket.Relation
	queue := []string{fromID, toID}
	for len(queue) > 0 && len(out) < 100 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		rels, _, err := tickets.ListRelations(ctx, id, 0, 100)
		if err != nil {
			return nil, fmt.Errorf("list relations: %w", err)
		}
		for _, r := range rels {
			if r.Type != ticket.RelationBlockedBy {
				continue
			}
			out = append(out, r)
			if _, known := seen[r.FromTicketID]; !known {
				queue = append(queue, r.FromTicketID)
			}
			if _, known := seen[r.ToTicketID]; !known {
				queue = append(queue, r.ToTicketID)
			}
		}
	}
	return out, nil
}
