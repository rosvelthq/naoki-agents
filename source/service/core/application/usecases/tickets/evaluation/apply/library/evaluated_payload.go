package library

import (
	"fmt"
	"strings"

	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/domain/ticket"
)

func BuildEvaluatedPayload(
	verdict ticket.EvaluationVerdict,
	complexity ticket.ComplexityTier,
	confidence int,
	summary, reasoning string,
) evalpayload.Payload {
	summary = strings.TrimSpace(summary)
	reasoning = strings.TrimSpace(reasoning)
	return evalpayload.Payload{
		DisplayMessage:   buildEvaluatedDisplay(complexity, confidence, summary, reasoning),
		TechnicalMessage: buildEvaluatedTechnical(verdict, complexity, confidence, summary, reasoning),
		Verdict:          string(verdict),
		Complexity:       string(complexity),
		Confidence:       confidence,
	}
}

func buildEvaluatedDisplay(complexity ticket.ComplexityTier, confidence int, summary, reasoning string) string {
	var b strings.Builder
	b.WriteString("### Evaluation\n\n")
	writeComplexityLine(&b, complexity, confidence)
	writeSummaryReasoning(&b, summary, reasoning, false)
	return strings.TrimSpace(b.String())
}

func buildEvaluatedTechnical(verdict ticket.EvaluationVerdict, complexity ticket.ComplexityTier, confidence int, summary, reasoning string) string {
	var b strings.Builder
	b.WriteString("## Evaluation context\n\n")
	fmt.Fprintf(&b, "**Verdict:** %s\n", verdict)
	writeComplexityLine(&b, complexity, confidence)
	writeSummaryReasoning(&b, summary, reasoning, true)
	return strings.TrimSpace(b.String())
}

func writeComplexityLine(b *strings.Builder, complexity ticket.ComplexityTier, confidence int) {
	if c := string(complexity); c != "" {
		fmt.Fprintf(b, "**Complexity:** %s · **Confidence:** %d/100\n\n", c, confidence)
	} else if confidence > 0 {
		fmt.Fprintf(b, "**Confidence:** %d/100\n\n", confidence)
	}
}

func writeSummaryReasoning(b *strings.Builder, summary, reasoning string, sections bool) {
	if summary != "" {
		if sections {
			b.WriteString("### Summary\n\n")
		}
		b.WriteString(summary)
		b.WriteByte('\n')
	}
	if reasoning != "" {
		if sections {
			b.WriteString("\n### Reasoning\n\n")
		} else {
			b.WriteString("\n**Reasoning**\n\n")
		}
		b.WriteString(reasoning)
		b.WriteByte('\n')
	}
}
