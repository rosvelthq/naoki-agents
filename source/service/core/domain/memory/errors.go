package memory

import "errors"

var (
	ErrInvalid         = errors.New("memory: invalid")
	ErrNoteNotFound    = errors.New("memory: note not found")
	ErrDuplicateNote   = errors.New("memory: duplicate note")
	ErrActiveMapExists = errors.New("memory: repository already has an active map")
	ErrLimitReached    = errors.New("memory: limit reached")
	ErrSensitive       = errors.New("memory: content looks sensitive")
)
