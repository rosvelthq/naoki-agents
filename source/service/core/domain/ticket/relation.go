package ticket

import "time"

type RelationType string

const (
	RelationChildOf    RelationType = "CHILD_OF"
	RelationBlockedBy  RelationType = "BLOCKED_BY"
	RelationForkedFrom RelationType = "FORKED_FROM"
)

type Relation struct {
	ID             string
	OrganizationID string
	FromTicketID   string
	ToTicketID     string
	Type           RelationType
	TurnID         string
	CreatedAt      time.Time
}

// Relations groups a ticket's relations by semantic role.
type Relations struct {
	Parent     *Relation
	Children   []Relation
	BlockedBy  []Relation
	Blocks     []Relation
	ForkedFrom *Relation
}

// NewRelations partitions a flat slice of relations into semantic buckets
// relative to the given ticketID.
func NewRelations(ticketID string, all []Relation) Relations {
	var r Relations
	for _, rel := range all {
		switch rel.Type {
		case RelationChildOf:
			if rel.FromTicketID == ticketID {
				r.Parent = &rel
			} else {
				r.Children = append(r.Children, rel)
			}
		case RelationBlockedBy:
			if rel.FromTicketID == ticketID {
				r.BlockedBy = append(r.BlockedBy, rel)
			} else {
				r.Blocks = append(r.Blocks, rel)
			}
		case RelationForkedFrom:
			if rel.FromTicketID == ticketID {
				r.ForkedFrom = &rel
			}
		}
	}
	return r
}
