package core

// WriteGuard is the host's policy over files the agent writes. The runtime
// has none of its own: Naoki's (a protected .gitignore) comes in through here.
//
// Protects says whether a path is guarded at all, so an unguarded write does
// not pay for reading the file first. Check sees the current and the new
// content of a guarded path and either allows the write or returns the
// message the model gets instead.
type WriteGuard interface {
	Protects(path string) bool
	Check(path, before, after string, confirmProtected bool, reason string) (message string, allowed bool)
}
