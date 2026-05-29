package library

import (
	"fmt"
	"sort"
	"strings"

	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
)

// MarkerPrefix is the HTML comment leading every plan-04 evaluation post.
// It carries the job ID so de-duplication can be done with a substring
// match — no structured parsing needed on the read path.
const MarkerPrefix = "<!-- naoki-evaluation:"

// Marker returns the full marker comment for a job. Always the first line
// of a rendered post so it survives truncation.
func Marker(jobID string) string {
	return fmt.Sprintf("%s%s -->", MarkerPrefix, jobID)
}

// HasMarker reports whether body contains a marker for any job ID.
func HasMarker(body string) bool {
	return strings.Contains(body, MarkerPrefix)
}

// HasMarkerForJob reports whether body carries the specific job's marker.
func HasMarkerForJob(body, jobID string) bool {
	return strings.Contains(body, Marker(jobID))
}

// maxSummaryChars caps the per-ticket rendered summary so an oversize LLM
// answer can't blow past comment-size limits when the body is mirrored
// to GitHub later.
const maxSummaryChars = 6000

// Format turns an evaluation Result into the canonical post markdown.
//
// The output reflects the structured ticket-level outputs of plan-04:
// complexity, confidence, summary. The list of inspected repos is shown
// as supporting context — repos are not first-class in the evaluation
// vocabulary anymore.
func Format(ticketTitle string, r processevaluation.Result) string {
	var b strings.Builder
	b.WriteString(Marker(r.JobID))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "### Naoki Evaluation — %s\n\n", strings.TrimSpace(ticketTitle))

	if len(r.Tickets) == 0 {
		b.WriteString("_No ticket evaluation was produced._\n\n")
	}
	for _, t := range r.Tickets {
		fmt.Fprintf(&b, "**Complexity:** %s &nbsp;&nbsp; **Confidence:** %d/100\n\n",
			t.Complexity, t.Confidence)
		b.WriteString("**Summary**\n\n")
		b.WriteString(truncate(strings.TrimSpace(t.Summary), maxSummaryChars))
		b.WriteString("\n\n")
		if reasoning := strings.TrimSpace(t.Reasoning); reasoning != "" {
			b.WriteString("**Reasoning**\n\n")
			b.WriteString(truncate(reasoning, maxSummaryChars))
			b.WriteString("\n\n")
		}
	}

	if len(r.RepoKeys) > 0 {
		b.WriteString("**Repositories inspected**\n\n")
		keys := append([]string(nil), r.RepoKeys...)
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "- %s\n", k)
		}
		b.WriteByte('\n')
	}

	fmt.Fprintf(&b, "_Posted by naoki[bot] • job %s_\n", r.JobID)
	return b.String()
}

// truncate returns s or s[:n]+"…" when too long.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
