package library

import (
	"fmt"
	"strings"

	reviewpayload "naokiagents/service/core/application/library/ticketeventappend/reviewed"
	"naokiagents/service/core/domain/codereview"
)

func BuildReviewedPayload(review codereview.Review) reviewpayload.Payload {
	return reviewpayload.Payload{
		Message:   buildReviewMessage(review),
		AttemptID: review.AttemptID,
		Verdict:   string(review.Verdict),
		Score:     review.Score,
		Findings:  review.Findings,
	}
}

func buildReviewMessage(review codereview.Review) string {
	summary := strings.TrimSpace(review.Summary)
	var b strings.Builder
	b.WriteString("### Code review\n\n")
	fmt.Fprintf(&b, "**Verdict:** %s · **Score:** %d/100\n\n", review.Verdict, review.Score)
	if summary != "" {
		b.WriteString(summary)
		b.WriteByte('\n')
	}
	if len(review.Findings) > 0 {
		b.WriteString("\n**Findings**\n\n")
		for _, f := range review.Findings {
			fmt.Fprintf(&b, "- [%s] %s", f.Kind, f.Description)
			if f.File != "" {
				fmt.Fprintf(&b, " (`%s`)", f.File)
			}
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}
