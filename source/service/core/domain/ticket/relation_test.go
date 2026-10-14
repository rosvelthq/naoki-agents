package ticket_test

import (
	"testing"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func TestNewRelations(t *testing.T) {
	now := time.Now()
	const thisTicket = "ticket-1"

	t.Run("empty slice", func(t *testing.T) {
		r := ticket.NewRelations(thisTicket, nil)
		if r.Parent != nil {
			t.Error("expected nil Parent")
		}
		if len(r.Children) != 0 {
			t.Errorf("Children = %d, want 0", len(r.Children))
		}
		if len(r.BlockedBy) != 0 {
			t.Errorf("BlockedBy = %d, want 0", len(r.BlockedBy))
		}
		if len(r.Blocks) != 0 {
			t.Errorf("Blocks = %d, want 0", len(r.Blocks))
		}
	})

	t.Run("single parent", func(t *testing.T) {
		rel := ticket.Relation{
			ID: "r-1", FromTicketID: thisTicket, ToTicketID: "parent-1",
			Type: ticket.RelationChildOf, CreatedAt: now,
		}
		r := ticket.NewRelations(thisTicket, []ticket.Relation{rel})
		if r.Parent == nil {
			t.Fatal("expected Parent to be set")
		}
		if r.Parent.ToTicketID != "parent-1" {
			t.Errorf("Parent.ToTicketID = %q, want %q", r.Parent.ToTicketID, "parent-1")
		}
		if len(r.Children) != 0 {
			t.Errorf("Children = %d, want 0", len(r.Children))
		}
	})

	t.Run("single child", func(t *testing.T) {
		rel := ticket.Relation{
			ID: "r-2", FromTicketID: "child-1", ToTicketID: thisTicket,
			Type: ticket.RelationChildOf, CreatedAt: now,
		}
		r := ticket.NewRelations(thisTicket, []ticket.Relation{rel})
		if r.Parent != nil {
			t.Error("expected nil Parent")
		}
		if len(r.Children) != 1 {
			t.Fatalf("Children = %d, want 1", len(r.Children))
		}
		if r.Children[0].FromTicketID != "child-1" {
			t.Errorf("Children[0].FromTicketID = %q, want %q", r.Children[0].FromTicketID, "child-1")
		}
	})

	t.Run("blocked by", func(t *testing.T) {
		rel := ticket.Relation{
			ID: "r-3", FromTicketID: thisTicket, ToTicketID: "blocker-1",
			Type: ticket.RelationBlockedBy, CreatedAt: now,
		}
		r := ticket.NewRelations(thisTicket, []ticket.Relation{rel})
		if len(r.BlockedBy) != 1 {
			t.Fatalf("BlockedBy = %d, want 1", len(r.BlockedBy))
		}
		if r.BlockedBy[0].ToTicketID != "blocker-1" {
			t.Errorf("BlockedBy[0].ToTicketID = %q, want %q", r.BlockedBy[0].ToTicketID, "blocker-1")
		}
		if len(r.Blocks) != 0 {
			t.Errorf("Blocks = %d, want 0", len(r.Blocks))
		}
	})

	t.Run("blocks other", func(t *testing.T) {
		rel := ticket.Relation{
			ID: "r-4", FromTicketID: "other-1", ToTicketID: thisTicket,
			Type: ticket.RelationBlockedBy, CreatedAt: now,
		}
		r := ticket.NewRelations(thisTicket, []ticket.Relation{rel})
		if len(r.Blocks) != 1 {
			t.Fatalf("Blocks = %d, want 1", len(r.Blocks))
		}
		if r.Blocks[0].FromTicketID != "other-1" {
			t.Errorf("Blocks[0].FromTicketID = %q, want %q", r.Blocks[0].FromTicketID, "other-1")
		}
		if len(r.BlockedBy) != 0 {
			t.Errorf("BlockedBy = %d, want 0", len(r.BlockedBy))
		}
	})

	t.Run("mixed relations", func(t *testing.T) {
		rels := []ticket.Relation{
			{ID: "r-1", FromTicketID: thisTicket, ToTicketID: "parent-1", Type: ticket.RelationChildOf, CreatedAt: now},
			{ID: "r-2", FromTicketID: "child-1", ToTicketID: thisTicket, Type: ticket.RelationChildOf, CreatedAt: now},
			{ID: "r-3", FromTicketID: thisTicket, ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy, CreatedAt: now},
			{ID: "r-4", FromTicketID: "other-1", ToTicketID: thisTicket, Type: ticket.RelationBlockedBy, CreatedAt: now},
		}
		r := ticket.NewRelations(thisTicket, rels)
		if r.Parent == nil || r.Parent.ToTicketID != "parent-1" {
			t.Errorf("expected Parent pointing to parent-1")
		}
		if len(r.Children) != 1 || r.Children[0].FromTicketID != "child-1" {
			t.Errorf("expected 1 child from child-1")
		}
		if len(r.BlockedBy) != 1 || r.BlockedBy[0].ToTicketID != "blocker-1" {
			t.Errorf("expected 1 blocker blocker-1")
		}
		if len(r.Blocks) != 1 || r.Blocks[0].FromTicketID != "other-1" {
			t.Errorf("expected 1 blocks other-1")
		}
	})
}

func TestNewRelationsForkedFrom(t *testing.T) {
	const thisTicket = "ticket-1"
	rel := ticket.Relation{ID: "fork-1", FromTicketID: thisTicket, ToTicketID: "origin-1", Type: ticket.RelationForkedFrom, TurnID: "turn-1"}
	got := ticket.NewRelations(thisTicket, []ticket.Relation{rel})
	if got.ForkedFrom == nil || *got.ForkedFrom != rel {
		t.Fatalf("forked from = %+v", got.ForkedFrom)
	}
}
