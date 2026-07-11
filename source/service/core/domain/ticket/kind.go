package ticket

// Kind discriminates pipeline tickets from interactive workspace sessions.
type Kind string

const (
	KindStandard    Kind = "STANDARD"
	KindInteractive Kind = "INTERACTIVE"
)

// IsInteractive reports whether the ticket is an interactive session.
func (t *Ticket) IsInteractive() bool {
	if t == nil {
		return false
	}
	return t.Kind == KindInteractive
}
