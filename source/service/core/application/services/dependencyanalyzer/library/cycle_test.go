package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
	"naokiagents/service/core/domain/ticket"
)

func TestWouldCreateCycle_AB(t *testing.T) {
	rels := []ticket.Relation{{FromTicketID: "B", ToTicketID: "A", Type: ticket.RelationBlockedBy}}
	if !library.WouldCreateCycle(rels, "A", "B") {
		t.Fatal("expected cycle A↔B")
	}
}

func TestWouldCreateCycle_NoCycle(t *testing.T) {
	if library.WouldCreateCycle(nil, "A", "B") {
		t.Fatal("unexpected cycle")
	}
}
