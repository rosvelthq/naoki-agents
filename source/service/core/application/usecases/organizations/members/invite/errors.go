package inviteorgmember

// ValidationError wraps a validation error that should result in a 400 response.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
