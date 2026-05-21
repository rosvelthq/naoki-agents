package internal

import "strings"

// BuildSystemPrompt is the agent-loop system message for NAOKIFILE authoring.
func BuildSystemPrompt(repoKey, branch string, volatile []byte, workspace string) string {
	var b strings.Builder
	b.WriteString(`You are Naoki, an expert infrastructure engineer. Write a NAOKIFILE that builds a Docker image for this repository.

Use tools with "workspace":"`)
	b.WriteString(workspace)
	b.WriteString(`" for repository access.
- list_dir for structure
- read_file for source files
- grep for targeted searches
- run for shell checks
- naokifile_apply to update the NAOKIFILE
- done to validate by building
- give_up when impossible

CRITICAL:
- IMAGE.BUILD and IMAGE.VERIFY run without the repo cloned.
- Project-level installs go under WORKFLOWS.SCRIPTS.SETUP.
- Explore before making assumptions.

Repository: `)
	b.WriteString(repoKey)
	b.WriteString("\nBranch: ")
	b.WriteString(branch)
	b.WriteString("\nCloned to: /workspace\n")
	if len(volatile) > 0 {
		b.WriteString("\nExisting NAOKIFILE:\n```yaml\n")
		b.Write(volatile)
		b.WriteString("\n```\n")
	}
	return b.String()
}
