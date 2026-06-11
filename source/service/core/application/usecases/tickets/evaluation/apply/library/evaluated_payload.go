package library

import (
	evaldisplay "naokiagents/service/core/application/usecases/tickets/evaluation/library"
	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/domain/ticket"
)

func BuildEvaluatedPayload(
	verdict ticket.EvaluationVerdict,
	complexity ticket.ComplexityTier,
	confidence int,
	summary, reasoning string,
	repoKeys []string,
) evalpayload.Payload {
	display := evaldisplay.FormatDisplayMessage(summary)
	return evalpayload.Payload{
		DisplayMessage:   buildEvaluatedDisplay(display),
		TechnicalMessage: evaldisplay.FormatTechnicalMessage(summary, reasoning, repoKeys),
		Verdict:          string(verdict),
		Complexity:       string(complexity),
		Confidence:       confidence,
	}
}

func buildEvaluatedDisplay(body string) string {
	if body == "" {
		return "### Evaluation"
	}
	return "### Evaluation\n\n" + body
}
