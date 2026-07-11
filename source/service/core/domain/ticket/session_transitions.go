package ticket

// SessionAllowedTransitions is the INTERACTIVE subgraph (D-18, D-26).
// DONE is terminal; DELIVERED is never allowed.
var SessionAllowedTransitions = map[Status][]Status{
	StatusInProgress: {StatusInReview, StatusDone, StatusCancelled},
	StatusInReview:   {StatusInProgress, StatusDone, StatusCancelled},
	StatusDone:       {},
	StatusCancelled:  {},
}

// ValidateSessionTransition returns nil when from→to is allowed for INTERACTIVE
// tickets (including no-op). Rejects DELIVERED and any status outside the subgraph.
func ValidateSessionTransition(from, to Status) error {
	if from == to {
		return nil
	}
	if to == StatusDelivered {
		return InvalidTransitionError{From: from, To: to}
	}
	allowed, ok := SessionAllowedTransitions[from]
	if !ok {
		return InvalidTransitionError{From: from, To: to}
	}
	for _, s := range allowed {
		if s == to {
			return nil
		}
	}
	return InvalidTransitionError{From: from, To: to}
}

// IsSessionTerminal reports whether status ends an interactive session.
func IsSessionTerminal(s Status) bool {
	return s == StatusDone || s == StatusCancelled
}
