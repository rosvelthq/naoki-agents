package memory

import "errors"

var (
	ErrInvalid         = errors.New("memory: invalid")
	ErrNoteNotFound    = errors.New("memory: note not found")
	ErrDuplicateNote   = errors.New("memory: duplicate note")
	ErrActiveMapExists = errors.New("memory: repository already has an active map")
	ErrLimitReached    = errors.New("memory: limit reached")
	ErrSensitive       = errors.New("memory: content looks sensitive")
	// ErrConflict is a change the note's current state does not allow (editing
	// an archived note, approving one that is not proposed).
	ErrConflict = errors.New("memory: note state does not allow this change")
)
