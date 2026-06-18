package library

import (
	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	evaldisplay "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
	"naokiagents/service/core/domain/ticket"
)

func BuildEvaluatedPayload(
	verdict ticket.EvaluationVerdict,
	effort ticket.Effort,
	confidence int,
	summary, reasoning string,
	repoKeys []string,
) evalpayload.Payload {
	display := evaldisplay.FormatDisplayMessage(summary)
	return evalpayload.Payload{
		DisplayMessage:   buildEvaluatedDisplay(display),
		TechnicalMessage: evaldisplay.FormatTechnicalMessage(summary, reasoning, repoKeys),
		Verdict:          string(verdict),
		Effort:           string(effort),
		Confidence:       confidence,
	}
}

func buildEvaluatedDisplay(body string) string {
	if body == "" {
		return "### Evaluation"
	}
	return "### Evaluation\n\n" + body
}
