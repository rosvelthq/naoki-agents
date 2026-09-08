package library

import (
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestSystemPrompt_GenericPlanning_NoCSS(t *testing.T) {
	for _, want := range []string{
		"UI/backend/both",
		"Default EXECUTE",
		"submit_evaluation",
	} {
		if !strings.Contains(SystemPrompt, want) {
			t.Errorf("SystemPrompt missing %q", want)
		}
	}
	for _, avoid := range []string{"Tailwind", "styling solution", "visual/UI intent", "CSS"} {
		if strings.Contains(SystemPrompt, avoid) {
			t.Errorf("SystemPrompt must not contain UI/CSS rule %q", avoid)
		}
	}
}

func TestBuildUserPrompt_TicketOnly(t *testing.T) {
	tk := &ticket.Ticket{ID: "t-1", Name: "Task", Description: "Do something"}
	body := BuildUserPrompt(tk, []RepoInventory{{
		Repo:      ResolvedRepo{Owner: "acme", Name: "app"},
		Inventory: "### tree\nshould-not-appear",
	}}, []string{"t-1"})
	if !strings.Contains(body, "ID: t-1") || !strings.Contains(body, "Do something") {
		t.Fatalf("ticket missing: %q", body)
	}
	for _, avoid := range []string{"### tree", "Required output", "submit_evaluation", "Repositories", "effort"} {
		if strings.Contains(body, avoid) {
			t.Errorf("user prompt must stay ticket-only; found %q in %q", avoid, body)
		}
	}
}

func TestFormatWorkspaceSeed_IncludesListDirProps(t *testing.T) {
	seed := FormatWorkspaceSeed(
		[]RepoWorkspaceRow{{
			RepoKey: "acme-org/acme-app",
			Branch:  "stage",
			Face:    "web",
			Workdir: "/workspace",
			ListDir: `listed[1,]{path,kind,child_count}:
  src/,dir,2
omitted[1,]{path,reason}:
  .git,vcs
chunk{offset,limit,has_more,child_limit}:
  0,25,false,5
items_count: 1`,
		}},
		[]ServiceWorkspaceRow{{Name: "web", Port: 8080, RepoKey: "acme-org/acme-app"}},
	)
	for _, want := range []string{
		"## Workspace",
		"repos[1,]{repo,branch,pod,workdir}",
		"github.com/acme-org/acme-app,stage,web,/workspace",
		"services[1,]{name,port,repo}",
		"web,8080,github.com/acme-org/acme-app",
		"## Seed list_dir (root)",
		"### web — acme-org/acme-app",
		"omitted[1,]{path,reason}:",
		"chunk{offset,limit,has_more,child_limit}:",
		"items_count: 1",
	} {
		if !strings.Contains(seed, want) {
			t.Errorf("seed missing %q\n%s", want, seed)
		}
	}
}
