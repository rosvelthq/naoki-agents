package ticket

import (
	"naokiagents/service/core/domain/outbound"
	domainticket "naokiagents/service/core/domain/ticket"
)

type triggerKey struct {
	Status  domainticket.Status
	Agentic domainticket.Agentic
}

var triggers = map[triggerKey]outbound.Template{
	{Status: domainticket.StatusInReview, Agentic: domainticket.AgenticRejected}:     outbound.TemplateReviewRequested,
	{Status: domainticket.StatusInReview, Agentic: domainticket.AgenticMergeFailed}:  outbound.TemplateReviewRequested,
	{Status: domainticket.StatusInReview, Agentic: domainticket.AgenticReviewFailed}: outbound.TemplateReviewRequested,
	{Status: domainticket.StatusBlocked, Agentic: domainticket.AgenticAmbiguous}:     outbound.TemplateClarificationNeeded,
	{Status: domainticket.StatusBlocked, Agentic: domainticket.AgenticUnworkable}:    outbound.TemplateBlockedExternal,
	{Status: domainticket.StatusBlocked, Agentic: domainticket.AgenticComplex}:       outbound.TemplateBlockedExternal,
	{Status: domainticket.StatusBlocked, Agentic: domainticket.AgenticDependency}:    outbound.TemplateBlockedExternal,
	{Status: domainticket.StatusDone}:                                                outbound.TemplateInvestigationDone,
}

// Trigger returns the template for (status, agentic), or ("", false) when outbound does not apply.
func Trigger(status domainticket.Status, agentic domainticket.Agentic) (outbound.Template, bool) {
	if tpl, ok := triggers[triggerKey{Status: status, Agentic: agentic}]; ok {
		return tpl, true
	}
	return "", false
}
