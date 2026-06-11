package organization

import "time"

type DirectiveKind string

const (
	DirectiveCommand    DirectiveKind = "COMMAND"
	DirectiveConvention DirectiveKind = "CONVENTION"
	DirectiveRule       DirectiveKind = "RULE"
	DirectiveWorkflow   DirectiveKind = "WORKFLOW"
	DirectiveGuide      DirectiveKind = "GUIDE"
)

// DirectiveRel holds optional match dimensions. Empty slices mean "no filter".
type DirectiveRel struct {
	Agents       []string
	Projects     []string
	Repositories []string
	Globs        []string
	JobKinds     []string
}

type Directive struct {
	ID             string
	OrganizationID string
	Kind           DirectiveKind
	Name           string
	Description    string
	Content        string
	Rel            DirectiveRel
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
