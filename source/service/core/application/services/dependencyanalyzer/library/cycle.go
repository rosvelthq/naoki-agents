package library

import (
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

const maxCycleDepth = 10

var ErrBlockedByCycle = fmt.Errorf("dependencyanalyzer: BLOCKED_BY would create cycle")

// WouldCreateCycle reports whether adding dependent→blocker BLOCKED_BY closes a loop.
func WouldCreateCycle(relations []ticket.Relation, dependentID, blockerID string) bool {
	if dependentID == "" || blockerID == "" || dependentID == blockerID {
		return true
	}
	graph := blockedByGraph(relations)
	graph[dependentID] = append(graph[dependentID], blockerID)
	return hasCycle(graph, maxCycleDepth)
}

func blockedByGraph(relations []ticket.Relation) map[string][]string {
	g := make(map[string][]string)
	for _, r := range relations {
		if r.Type != ticket.RelationBlockedBy {
			continue
		}
		g[r.FromTicketID] = append(g[r.FromTicketID], r.ToTicketID)
	}
	return g
}

func hasCycle(g map[string][]string, cap int) bool {
	state := make(map[string]int) // 0=unseen,1=visiting,2=done
	var visit func(node string, depth int) bool
	visit = func(node string, depth int) bool {
		if depth > cap {
			return true
		}
		switch state[node] {
		case 1:
			return true
		case 2:
			return false
		}
		state[node] = 1
		for _, next := range g[node] {
			if visit(next, depth+1) {
				return true
			}
		}
		state[node] = 2
		return false
	}
	for node := range g {
		if visit(node, 0) {
			return true
		}
	}
	return false
}
