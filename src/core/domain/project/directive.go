package project

type DirectiveKind string

const (
	DirectiveKindCommand    DirectiveKind = "COMMAND"
	DirectiveKindConvention DirectiveKind = "CONVENTION"
	DirectiveKindRule       DirectiveKind = "RULE"
	DirectiveKindWorkflow   DirectiveKind = "WORKFLOW"
	DirectiveKindGuide      DirectiveKind = "GUIDE"
)

type Directive struct {
	ID          string
	ProjectID   string
	Kind        DirectiveKind
	Name        string
	Description string
	ApplyRules  string
	Content     string
}

func ParseDirectiveKind(s string) (DirectiveKind, bool) {
	switch s {
	case "command":
		return DirectiveKindCommand, true
	case "convention":
		return DirectiveKindConvention, true
	case "rule":
		return DirectiveKindRule, true
	case "workflow":
		return DirectiveKindWorkflow, true
	case "guide":
		return DirectiveKindGuide, true
	default:
		return "", false
	}
}

func (k DirectiveKind) Lower() string {
	switch k {
	case DirectiveKindCommand:
		return "command"
	case DirectiveKindConvention:
		return "convention"
	case DirectiveKindRule:
		return "rule"
	case DirectiveKindWorkflow:
		return "workflow"
	case DirectiveKindGuide:
		return "guide"
	default:
		return string(k)
	}
}
