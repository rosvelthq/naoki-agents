package library

import (
	"fmt"
	"strings"

	decomppayload "naokiagents/service/core/application/library/ticketeventappend/decomposed"
	"naokiagents/service/core/domain/ticketdecomposition"
)

func BuildDecomposedPayload(att ticketdecomposition.Attempt) decomppayload.Payload {
	summary := strings.TrimSpace(att.Summary)
	reasoning := strings.TrimSpace(att.Reasoning)
	return decomppayload.Payload{
		DisplayMessage:   buildDecomposedDisplay(summary, reasoning),
		TechnicalMessage: buildDecomposedTechnical(att, summary, reasoning),
		ParentTicketID:   att.ParentTicketID,
		Summary:          summary,
		Reasoning:        reasoning,
		ChildTicketIDs:   att.ChildTicketIDs,
		Source:           string(att.Source),
	}
}

func buildDecomposedDisplay(summary, reasoning string) string {
	var b strings.Builder
	b.WriteString("### Decomposition\n\n")
	writeSplitContent(&b, summary, reasoning, false)
	return strings.TrimSpace(b.String())
}

func buildDecomposedTechnical(att ticketdecomposition.Attempt, summary, reasoning string) string {
	var b strings.Builder
	b.WriteString("## Decomposition context\n\n")
	fmt.Fprintf(&b, "**Parent ticket:** %s\n\n", att.ParentTicketID)
	writeSplitContent(&b, summary, reasoning, true)
	if len(att.ChildTicketIDs) > 0 {
		b.WriteString("\n### Child tickets\n\n")
		for _, id := range att.ChildTicketIDs {
			fmt.Fprintf(&b, "- %s\n", id)
		}
	}
	return strings.TrimSpace(b.String())
}

func writeSplitContent(b *strings.Builder, summary, reasoning string, sections bool) {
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
