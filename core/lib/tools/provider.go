package tools

// Provider lists specs, executes by name, and supplies system-prompt docs.
// Implemented by adapters (e.g. system) or by Registry composite.
type Provider interface {
	Specs() []Spec
	Execute(call Call) Result
	SystemPrompt() string
}
