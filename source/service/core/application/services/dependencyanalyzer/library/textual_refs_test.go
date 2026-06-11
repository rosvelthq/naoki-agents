package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
	"naokiagents/service/core/domain/ticket"
)

func TestDetectTextualReferences_NKRef(t *testing.T) {
	peers := []ticket.Ticket{
		{ID: "self", Name: "self"},
		{ID: "peer-140", Name: "NK-140"},
	}
	got := library.DetectTextualReferences("depends on NK-140 for auth", "self", peers)
	if len(got) != 1 || got[0].PeerTicketID != "peer-140" {
		t.Fatalf("got %+v", got)
	}
}
