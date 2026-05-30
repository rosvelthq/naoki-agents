package library

import (
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/ticketexecution"
)

// EventStatus maps attempt status onto tkt_events status.
func EventStatus(s ticketexecution.Status) ticketevent.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticketevent.StatusSucceeded
	default:
		return ticketevent.StatusFailed
	}
}

// TargetTicketStatus is the ticket status branch for a terminal attempt.
func TargetTicketStatus(s ticketexecution.Status) ticket.Status {
	switch s {
	case ticketexecution.StatusSucceeded:
		return ticket.StatusInReview
	case ticketexecution.StatusGaveUp:
		return ticket.StatusBlocked
	case ticketexecution.StatusFailed,
		ticketexecution.StatusAborted:
		return ticket.StatusToDo
	default:
		return ""
	}
}

// FinalHopAgentic returns the agentic tag for the last hop of a move, or nil.
func FinalHopAgentic(target ticket.Status) *ticket.Agentic {
	switch target {
	case ticket.StatusBlocked:
		unworkable := ticket.AgenticUnworkable
		return &unworkable
	case ticket.StatusToDo:
		returned := ticket.AgenticReturned
		return &returned
	default:
		return nil
	}
}

// maxTransitionHops matches the cascade depth cap enforced by TransitionService.
const maxTransitionHops = 10

// TransitionPath returns the shortest valid multi-hop path between statuses,
// using the domain transition graph (Status.CanTransitionTo). Each hop in the
// returned slice is one TicketMoveService.Move call.
func TransitionPath(from, to ticket.Status) ([]ticket.Status, error) {
	if from == to {
		return nil, nil
	}
	path, ok := shortestTransitionPath(from, to)
	if !ok {
		return nil, fmt.Errorf("no valid transition path from %s to %s", from, to)
	}
	return path, nil
}

func shortestTransitionPath(from, to ticket.Status) ([]ticket.Status, bool) {
	type step struct {
		status ticket.Status
		path   []ticket.Status
	}
	queue := []step{{status: from}}
	visited := map[ticket.Status]bool{from: true}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range transitionNeighbors(cur.status) {
			if visited[next] {
				continue
			}
			path := append(append([]ticket.Status(nil), cur.path...), next)
			if len(path) > maxTransitionHops {
				continue
			}
			if next == to {
				return path, true
			}
			visited[next] = true
			queue = append(queue, step{status: next, path: path})
		}
	}
	return nil, false
}

func transitionNeighbors(s ticket.Status) []ticket.Status {
	candidates := []ticket.Status{
		ticket.StatusBacklog,
		ticket.StatusToDo,
		ticket.StatusInProgress,
		ticket.StatusInReview,
		ticket.StatusBlocked,
		ticket.StatusDone,
		ticket.StatusDelivered,
		ticket.StatusCancelled,
	}
	out := make([]ticket.Status, 0, len(candidates))
	for _, next := range candidates {
		if s.CanTransitionTo(next) {
			out = append(out, next)
		}
	}
	return out
}
