package outbound

// Template identifies a semantic outbound message (medium-agnostic).
type Template string

const (
	TemplateReviewRequested     Template = "review.requested"
	TemplateClarificationNeeded Template = "clarification.required"
	TemplateBlockedExternal     Template = "blocked.external"
	TemplateInvestigationDone   Template = "investigation.done"
)
