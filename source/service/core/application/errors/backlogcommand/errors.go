package backlogcommand

import "errors"

var (
	ErrNameRequired        = errors.New("backlog: name is required")
	ErrDescriptionTooLong  = errors.New("backlog: description must be 2000 characters or fewer")
)
