package library

import (
	"fmt"
	"strings"

	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	"naokiagents/service/core/domain/codereview"
)

// MarkerPrefix leads every code-review tracker post. Keyed on job ID so
// retries of the same job are idempotent without duplicating comments.
const MarkerPrefix = "<!-- naoki-code-review:"

// Marker returns the full HTML-comment marker for a job.
func Marker(jobID string) string {
	return fmt.Sprintf("%s%s -->", MarkerPrefix, jobID)
}

// HasMarkerForJob reports whether body contains the marker for jobID.
func HasMarkerForJob(body, jobID string) bool {
	return strings.Contains(body, Marker(jobID))
}

// FormatReviewBody renders the body for a GitHub PR review comment, with a score table.
func FormatReviewBody(result processcodereview.Response) string {
	var b strings.Builder

	b.WriteString("<!-- naoki-pr-review -->\n")
	b.WriteString("## Naoki — PR Review\n\n")

	// Score header with emoji
	emoji := scoreEmoji(result.Score)
	fmt.Fprintf(&b, "**Confidence Score: %d/100** %s\n\n", result.Score, emoji)

	// Scoring breakdown table
	b.WriteString("### Scoring Breakdown\n\n")
	b.WriteString("| Factor | Impact |\n|--------|--------|\n")

	criticals := filterFindings(result.Output.Findings, codereview.FindingCritical)
	improvements := filterFindings(result.Output.Findings, codereview.FindingImprovement)
	minors := filterFindings(result.Output.Findings, codereview.FindingMinor)

	if result.Output.LinesAdded > 500 {
		fmt.Fprintf(&b, "| Large diff (%d lines added) | -5 |\n", result.Output.LinesAdded)
	}
	if result.Output.LinesRemoved > 500 {
		fmt.Fprintf(&b, "| Large deletion (%d lines removed) | -3 |\n", result.Output.LinesRemoved)
	}
	if n := len(criticals); n > 0 {
		fmt.Fprintf(&b, "| %d critical finding(s) × -15 | -%d |\n", n, n*15)
	}
	if n := len(improvements); n > 0 {
		fmt.Fprintf(&b, "| %d improvement finding(s) × -5 | -%d |\n", n, n*5)
	}
	if !result.Output.HasTests {
		b.WriteString("| No test files in diff | -5 |\n")
	}
	fmt.Fprintf(&b, "| **Starting score** | **100** |\n")
	fmt.Fprintf(&b, "| **Final score** | **%d** |\n", result.Score)
	b.WriteByte('\n')

	// Review summary
	if s := strings.TrimSpace(result.Output.Summary); s != "" {
		b.WriteString("### Review Summary\n\n")
		b.WriteString(s)
		b.WriteString("\n\n")
	}

	// Findings tables
	if len(criticals) > 0 {
		b.WriteString("### Critical Issues\n\n")
		b.WriteString("| File | Issue |\n|------|-------|\n")
		for _, f := range criticals {
			fmt.Fprintf(&b, "| `%s` | %s |\n", f.File, f.Description)
		}
		b.WriteByte('\n')
	}
	if len(improvements) > 0 {
		b.WriteString("### Improvements\n\n")
		b.WriteString("| File | Issue |\n|------|-------|\n")
		for _, f := range improvements {
			fmt.Fprintf(&b, "| `%s` | %s |\n", f.File, f.Description)
		}
		b.WriteByte('\n')
	}
	if len(minors) > 0 {
		b.WriteString("### Minor Notes\n\n")
		b.WriteString("| File | Note |\n|------|------|\n")
		for _, f := range minors {
			fmt.Fprintf(&b, "| `%s` | %s |\n", f.File, f.Description)
		}
		b.WriteByte('\n')
	}

	// Decision
	b.WriteString("### Decision\n\n")
	if result.Verdict == codereview.VerdictApprove {
		b.WriteString("Code looks good. Attempting to merge.\n")
	} else {
		b.WriteString("Issues found — re-execution will be triggered after review.\n")
	}

	b.WriteString("\n---\n*Automated review by [Naoki](https://naoki.dev)*\n")
	return b.String()
}

// FormatTrackerComment renders the SYSTEM-thread comment body posted
// regardless of verdict.
func FormatTrackerComment(jobID string, result processcodereview.Response) string {
	var b strings.Builder
	b.WriteString(Marker(jobID))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "### Naoki Code Review — %s (score %d/100)\n\n",
		string(result.Verdict), result.Score)
	if s := strings.TrimSpace(result.Output.Summary); s != "" {
		b.WriteString(s)
		b.WriteString("\n\n")
	}
	if result.PRNumber > 0 {
		fmt.Fprintf(&b, "**Pull request:** `%s#%d`\n\n", result.RepoKey, result.PRNumber)
	}
	criticals := filterFindings(result.Output.Findings, codereview.FindingCritical)
	improvements := filterFindings(result.Output.Findings, codereview.FindingImprovement)
	if len(criticals)+len(improvements) > 0 {
		fmt.Fprintf(&b, "_%d critical, %d improvement finding(s)_\n",
			len(criticals), len(improvements))
	}
	return b.String()
}

func scoreEmoji(score int) string {
	switch {
	case score >= 80:
		return ":white_check_mark:"
	case score >= 60:
		return ":warning:"
	default:
		return ":x:"
	}
}

func filterFindings(fs []codereview.Finding, kind codereview.FindingKind) []codereview.Finding {
	var out []codereview.Finding
	for _, f := range fs {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}
