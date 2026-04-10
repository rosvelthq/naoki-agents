package project

type DirectiveKind string

const (
	DirectiveCommand    DirectiveKind = "COMMAND"
	DirectiveConvention DirectiveKind = "CONVENTION"
	DirectiveRule       DirectiveKind = "RULE"
	DirectiveWorkflow   DirectiveKind = "WORKFLOW"
	DirectiveGuide      DirectiveKind = "GUIDE"
)

type Directive struct {
	ID        string
	ProjectID string
	Kind      DirectiveKind
	Name      string
	Content   string
}
