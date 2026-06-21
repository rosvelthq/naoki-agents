package library

import (
	"fmt"
	"strings"

	codereviewlib "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library"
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

// MergeFailedMarkerID is the marker key for idempotent merge-failure SYSTEM notes.
func MergeFailedMarkerID(jobID string) string {
	return jobID + ":merge-failed"
}

// FormatReviewBody renders the body for a GitHub PR review comment, with a score table.
func FormatReviewBody(score int, verdict codereview.Verdict, review codereviewlib.ReviewOutput, autoMerge bool) string {
	var b strings.Builder

	b.WriteString("<!-- naoki-pr-review -->\n")
	b.WriteString("## Naoki — PR Review\n\n")

	emoji := scoreEmoji(score)
	fmt.Fprintf(&b, "**Confidence Score: %d/100** %s\n\n", score, emoji)

	b.WriteString("### Scoring Breakdown\n\n")
	b.WriteString("| Factor | Impact |\n|--------|--------|\n")

	criticals := filterFindings(review.Findings, codereview.FindingCritical)
	improvements := filterFindings(review.Findings, codereview.FindingImprovement)
	minors := filterFindings(review.Findings, codereview.FindingMinor)

	if review.LinesAdded > 500 {
		fmt.Fprintf(&b, "| Large diff (%d lines added) | -5 |\n", review.LinesAdded)
	}
	if review.LinesRemoved > 500 {
		fmt.Fprintf(&b, "| Large deletion (%d lines removed) | -3 |\n", review.LinesRemoved)
	}
	if n := len(criticals); n > 0 {
		fmt.Fprintf(&b, "| %d critical finding(s) × -15 | -%d |\n", n, n*15)
	}
	if n := len(improvements); n > 0 {
		fmt.Fprintf(&b, "| %d improvement finding(s) × -5 | -%d |\n", n, n*5)
	}
	if !review.HasTests {
		b.WriteString("| No test files in diff | -5 |\n")
	}
	fmt.Fprintf(&b, "| **Starting score** | **100** |\n")
	fmt.Fprintf(&b, "| **Final score** | **%d** |\n", score)
	b.WriteByte('\n')

	if s := strings.TrimSpace(review.Summary); s != "" {
		b.WriteString("### Review Summary\n\n")
		b.WriteString(s)
		b.WriteString("\n\n")
	}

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

	b.WriteString("### Decision\n\n")
	if verdict == codereview.VerdictApprove {
		if autoMerge {
			b.WriteString("Code looks good. Attempting to merge.\n")
		} else {
			b.WriteString("Code looks good. Ready for manual merge.\n")
		}
	} else {
		b.WriteString("Issues found — manual follow-up required.\n")
	}

	b.WriteString("\n---\n*Automated review by [Naoki](https://naoki.dev)*\n")
	return b.String()
}

// FormatTrackerComment renders the SYSTEM-thread comment body posted
// regardless of verdict.
func FormatTrackerComment(jobID string, verdict codereview.Verdict, score, prNumber int, repoKey string, review codereviewlib.ReviewOutput) string {
	var b strings.Builder
	b.WriteString(Marker(jobID))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "### Naoki Code Review — %s (score %d/100)\n\n",
		string(verdict), score)
	if s := strings.TrimSpace(review.Summary); s != "" {
		b.WriteString(s)
		b.WriteString("\n\n")
	}
	if prNumber > 0 {
		fmt.Fprintf(&b, "**Pull request:** `%s#%d`\n\n", repoKey, prNumber)
	}
	criticals := filterFindings(review.Findings, codereview.FindingCritical)
	improvements := filterFindings(review.Findings, codereview.FindingImprovement)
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

// FormatMergeFailedNote renders a SYSTEM-thread note when MergePR fails.
func FormatMergeFailedNote(jobID, repoKey string, prNumber int, mergeErr error) string {
	var b strings.Builder
	b.WriteString(Marker(MergeFailedMarkerID(jobID)))
	b.WriteByte('\n')
	b.WriteString("### Naoki — merge failed\n\n")
	if prNumber > 0 && repoKey != "" {
		fmt.Fprintf(&b, "**Pull request:** `%s#%d`\n\n", repoKey, prNumber)
	}
	if mergeErr != nil {
		fmt.Fprintf(&b, "**Error:** %s\n", mergeErr.Error())
	}
	return b.String()
}
