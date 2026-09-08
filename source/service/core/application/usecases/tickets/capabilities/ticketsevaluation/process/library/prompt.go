package library

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

// BuildUserPrompt is the human-side LLM message: ticket only.
// Workspace seed and verdict rules live on the system side; submit_evaluation
// shape is defined by the tool schema.
func BuildUserPrompt(primary *ticket.Ticket, _ []RepoInventory, _ []string) string {
	if primary == nil {
		return ""
	}
	return fmt.Sprintf("ID: %s\nName: %s\nDescription:\n%s",
		primary.ID, strings.TrimSpace(primary.Name), strings.TrimSpace(primary.Description))
}

// SystemPrompt frames the evaluation task for the shared agent loop.
const SystemPrompt = `You are Naoki evaluating a ticket against linked repositories.

Decide effort (LIGHT|MODERATE|HEAVY), verdict (EXECUTE|DECOMPOSE|AMBIGUOUS|UNWORKABLE), confidence 0..100, and a concrete plan for execution (UI/backend/both, order, files/areas).

Default EXECUTE. DECOMPOSE only for ≥2 separable workstreams (distinct modules, repos, or independent backend vs frontend). One screen/feature is always EXECUTE. Effort ⊥ verdict. confidence < 60 → prefer AMBIGUOUS.

Before EXECUTE: check active peers (naoki_list_tickets; get/relations as needed). If another open ticket must land first, naoki_create_relation BLOCKED_BY from this ticket. Do not rearrange the board. Cross-org blocked.

Use mounted tools to inspect code. The seed below is orientation only. When ready, call submit_evaluation (schema is on the tool). No plain text.`

// RepoWorkspaceRow is one linked repo in the eval workspace seed.
type RepoWorkspaceRow struct {
	RepoKey string // owner/name
	Branch  string
	Face    string // primary NKI face / pod key
	Workdir string
	ListDir string // root list_dir TOON
}

// ServiceWorkspaceRow is one routed NKI face in the eval workspace seed.
type ServiceWorkspaceRow struct {
	Name    string
	Port    int
	RepoKey string
}

// FormatWorkspaceSeed builds the system-side Workspace + Seed list_dir block.
func FormatWorkspaceSeed(repos []RepoWorkspaceRow, services []ServiceWorkspaceRow) string {
	if len(repos) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Workspace\nrepos[%d,]{repo,branch,pod,workdir}\n", len(repos))
	for _, r := range repos {
		fmt.Fprintf(&b, "  github.com/%s,%s,%s,%s\n",
			r.RepoKey, emptyDash(r.Branch), emptyDash(r.Face), emptyDash(r.Workdir))
	}
	if len(services) > 0 {
		fmt.Fprintf(&b, "\nservices[%d,]{name,port,repo}\n", len(services))
		for _, s := range services {
			fmt.Fprintf(&b, "  %s,%d,github.com/%s\n", s.Name, s.Port, s.RepoKey)
		}
	}
	b.WriteString("\n## Seed list_dir (root)\n")
	for _, r := range repos {
		fmt.Fprintf(&b, "### %s — %s\n", emptyDash(r.Face), r.RepoKey)
		seed := strings.TrimSpace(r.ListDir)
		if seed == "" {
			b.WriteString("(unavailable)\n\n")
			continue
		}
		b.WriteString(seed)
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
