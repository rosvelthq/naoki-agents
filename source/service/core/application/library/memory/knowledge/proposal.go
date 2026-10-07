package knowledge

// Platform proposals and how a person at Naoki approves them.
//
// The memory promoter (adapters/workers/memorypromoter) turns lessons that
// several organizations learned about the same stack into PROPOSED platform
// notes. No agent reads a proposal. To review them, an operator:
//
//  1. Fetches them as seed files from the internal endpoint, guarded by the
//     same secret as the appvars reload:
//
//     curl -fsS -H "X-Appvars-Reload-Secret: $SECRET" "$HOST/internal/memory/proposals" > proposals.json
//
//  2. Writes each one under this package (path is relative to it):
//
//     jq -c '.proposals[]' proposals.json | while read -r p; do
//     jq -r .content <<<"$p" > "source/service/core/application/library/memory/knowledge/$(jq -r .path <<<"$p")"
//     done
//
//  3. Reads and edits every file (wording, tags; nothing that names a customer),
//     drops the ones not worth keeping, and opens a PR. Merging it is the
//     approval: on the next boot the seeder upserts each file by its key, which
//     is the proposal's source key, so that same row turns ACTIVE and keeps its
//     evidence. A proposal whose file is never merged stays PROPOSED and is
//     never proposed again; to let the promoter retry it later, archive the row
//     (status 'ARCHIVED', archived_at now()) and the 90-day cleanup removes it.

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/memory"
)

// ProposalFile is a PROPOSED platform note rendered as a seed file.
type ProposalFile struct {
	// Path is where the file goes, relative to this package: platform/<name>.md.
	Path     string                   `json:"path"`
	Content  string                   `json:"content"`
	Key      string                   `json:"key"`
	Evidence memory.PromotionEvidence `json:"evidence"`
}

// RenderProposal writes p in the frontmatter format of platform/*.md with the
// proposal's source key as key, and checks that Parse reads back the same note.
func RenderProposal(p memory.PlatformProposal) (ProposalFile, error) {
	n := p.Note
	if !memory.IsProposalKey(n.SourceKey) {
		return ProposalFile{}, fmt.Errorf("render proposal: %q is not a proposal key", n.SourceKey)
	}
	if err := n.Validate(); err != nil {
		return ProposalFile{}, fmt.Errorf("render proposal %s: %w", n.SourceKey, err)
	}
	title := strings.Join(strings.Fields(n.Title), " ")
	if title != n.Title {
		return ProposalFile{}, fmt.Errorf("render proposal %s: title must be one trimmed line", n.SourceKey)
	}
	for _, list := range [][]string{n.Audience, n.Tags} {
		for _, v := range list {
			if strings.ContainsAny(v, ",[]\"'\n") {
				return ProposalFile{}, fmt.Errorf("render proposal %s: %q cannot be written as a list entry", n.SourceKey, v)
			}
		}
	}
	evidence, err := json.Marshal(p.Evidence)
	if err != nil {
		return ProposalFile{}, fmt.Errorf("render proposal %s: %w", n.SourceKey, err)
	}

	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "key: %s\n", n.SourceKey)
	b.WriteString("scope: PLATFORM\n")
	fmt.Fprintf(&b, "kind: %s\n", n.Kind)
	b.WriteString("nature: EXPERIENTIAL\n")
	fmt.Fprintf(&b, "audience: [%s]\n", strings.Join(n.Audience, ", "))
	fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(n.Tags, ", "))
	fmt.Fprintf(&b, "# evidence (counts only, from independent organizations): %s\n", evidence)
	b.WriteString("---\n")
	fmt.Fprintf(&b, "# %s\n\n%s\n", title, strings.TrimSpace(n.Body))

	path := "platform/" + strings.ReplaceAll(n.SourceKey, "/", "-") + ".md"
	content := b.String()
	back, _, err := Parse(path, content)
	if err != nil {
		return ProposalFile{}, fmt.Errorf("render proposal %s: does not parse: %w", n.SourceKey, err)
	}
	if back.SourceKey != n.SourceKey || back.ComputeHash() != n.ComputeHash() {
		return ProposalFile{}, fmt.Errorf("render proposal %s: does not read back as the same note", n.SourceKey)
	}
	return ProposalFile{Path: path, Content: content, Key: n.SourceKey, Evidence: p.Evidence}, nil
}
