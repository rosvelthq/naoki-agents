package library

import (
	"strings"

	analyzerlib "naokiagents/service/core/application/services/dependencyanalyzer/library"
	"naokiagents/service/core/domain/ticketexecution"
)

// ShippedPathsFromOutcomes extracts file paths from workspace outcome diffs.
func ShippedPathsFromOutcomes(outcomes []ticketexecution.WorkspaceOutcome) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, o := range outcomes {
		if !o.HasDelta() {
			continue
		}
		for _, p := range analyzerlib.PathsFromUnifiedDiff(o.Diff) {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// AppendDependencyBlockNote adds a post-publish dependency block notice to a PR body.
func AppendDependencyBlockNote(body, blockerTicketID, reason string) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(body))
	b.WriteString("\n\n---\n\n")
	b.WriteString("**Dependency conflict (post-publish):** ticket blocked after PR was opened.\n\n")
	if blockerTicketID != "" {
		b.WriteString("- Blocker ticket: `")
		b.WriteString(blockerTicketID)
		b.WriteString("`\n")
	}
	if reason := strings.TrimSpace(reason); reason != "" {
		b.WriteString("- Reason: ")
		b.WriteString(reason)
		b.WriteString("\n")
	}
	return b.String()
}
