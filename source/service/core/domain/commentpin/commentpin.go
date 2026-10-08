// Package commentpin models element-anchored preview comments on a ticket.
// A pin is org-scoped and positioned on a specific preview route via a CSS
// selector plus guest-document coordinates (Page*) that survive scroll.
package commentpin

import "time"

// Pin is a single comment anchor on a ticket preview, holding a small thread
// of messages.
type Pin struct {
	ID             string
	OrganizationID string
	TicketID       string
	// Route is the preview page the pin was placed on; pins only render on it.
	Route string
	// Endpoint identifies the preview service (<containerName>:<port>) that owns
	// this pin. Nil preserves pins created before endpoint-aware previews.
	Endpoint *string
	// Context identifies the picked element for AI-assisted resolution. Nil
	// preserves pins created before context-aware previews.
	Context *Context
	// Selector is the CSS selector of the anchored element.
	Selector string
	// Label is a short human tag for the anchored element (e.g. `<button>`).
	Label string
	// AnchorX/AnchorY is the last-known overlay-root position (fallback before
	// the guest reports scroll).
	AnchorX float64
	AnchorY float64
	// PageX/PageY is the anchor in guest-document coordinates (CSS px,
	// scroll-independent) — the source of truth for positioning.
	PageX     float64
	PageY     float64
	Resolved  bool
	CreatedBy *string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Messages is the pin thread, oldest first. Populated on reads.
	Messages []Message
}
