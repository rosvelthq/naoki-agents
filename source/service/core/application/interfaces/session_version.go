package interfaces

// SessionFinishedTurn is the conversation cut and optional code checkpoint
// resolved for a completed session turn.
type SessionFinishedTurn struct {
	Position int64
	HeadSHA  string
}
