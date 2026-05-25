package outbound

// ScopeKind identifies the boundary used to resolve audience and plan outbound.
type ScopeKind string

const (
	ScopeTicket ScopeKind = "TICKET"
)

// Scope is the subject of an outbound notification.
type Scope struct {
	Kind  ScopeKind `json:"kind"`
	Value string    `json:"value"`
}
