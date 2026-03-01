package tools

// Sink is where you add tools (e.g. system adapter's registry).
type Sink interface {
	Add(t Tool)
}
