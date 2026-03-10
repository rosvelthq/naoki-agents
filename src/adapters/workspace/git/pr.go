package git

import (
	"fmt"
	"strings"
)

// GeneratePRBody creates a structured PR description from issue context.
func GeneratePRBody(issueID, issueTitle, summary string, filesModified []string) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("## Issue\n\n**%s**: %s\n\n", issueID, issueTitle))

	if summary != "" {
		sb.WriteString(fmt.Sprintf("## Summary\n\n%s\n\n", summary))
	}

	if len(filesModified) > 0 {
		sb.WriteString("## Files Modified\n\n")
		for _, f := range filesModified {
			sb.WriteString(fmt.Sprintf("- `%s`\n", f))
		}
		sb.WriteString("\n")
	}

	return strings.TrimSpace(sb.String())
}
