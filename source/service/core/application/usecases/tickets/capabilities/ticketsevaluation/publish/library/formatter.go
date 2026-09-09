package library

import (
	"fmt"
	"sort"
	"strings"

	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
)

// FormatInput is the pure data needed to render an evaluation system-thread post.
type FormatInput struct {
	JobLogID string
	JobID    string
	Tickets  []evallib.TicketEvaluation
	RepoKeys []string
}

// MarkerPrefix is the HTML comment leading every evaluation SYSTEM transcript parent.
const MarkerPrefix = "<!-- nkjob:"

// Marker returns <!-- nkjob:{jobLogId}@{jobId} --> for one claim/attempt.
func Marker(jobLogID, jobID string) string {
	return fmt.Sprintf("%s%s@%s -->", MarkerPrefix, strings.TrimSpace(jobLogID), strings.TrimSpace(jobID))
}

// HasMarker reports whether body contains an nkjob marker (or legacy evaluation marker).
func HasMarker(body string) bool {
	return strings.Contains(body, MarkerPrefix) || strings.Contains(body, "<!-- naoki-evaluation:")
}

// HasMarkerForJob reports whether body carries a marker for the job
// (nkjob:*@{jobID} or legacy <!-- naoki-evaluation:{jobID} -->).
func HasMarkerForJob(body, jobID string) bool {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return false
	}
	if strings.Contains(body, "@"+jobID+" -->") {
		return true
	}
	return strings.Contains(body, "<!-- naoki-evaluation:"+jobID+" -->")
}

// maxSummaryChars caps the per-ticket rendered summary so an oversize LLM
// answer can't blow past comment-size limits when the body is mirrored
// to GitHub later.
const maxSummaryChars = 6000

// Format turns evaluation output into the canonical post markdown.
func Format(ticketTitle string, in FormatInput) string {
	var b strings.Builder
	b.WriteString(Marker(in.JobLogID, in.JobID))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "### Naoki Evaluation — %s\n\n", strings.TrimSpace(ticketTitle))

	if len(in.Tickets) == 0 {
		b.WriteString("_No ticket evaluation was produced._\n\n")
	}
	for _, t := range in.Tickets {
		fmt.Fprintf(&b, "**Effort:** %s &nbsp;&nbsp; **Confidence:** %d/100\n\n",
			t.Effort, t.Confidence)
		b.WriteString("**Summary**\n\n")
		b.WriteString(truncate(strings.TrimSpace(t.Summary), maxSummaryChars))
		b.WriteString("\n\n")
		if reasoning := strings.TrimSpace(t.Reasoning); reasoning != "" {
			b.WriteString("**Reasoning**\n\n")
			b.WriteString(truncate(reasoning, maxSummaryChars))
			b.WriteString("\n\n")
		}
	}

	if len(in.RepoKeys) > 0 {
		b.WriteString("**Repositories inspected**\n\n")
		keys := append([]string(nil), in.RepoKeys...)
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "- %s\n", k)
		}
		b.WriteByte('\n')
	}

	fmt.Fprintf(&b, "_Posted by naoki[bot] • job %s_\n", in.JobID)
	return b.String()
}

// truncate returns s or s[:n]+"…" when too long.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
