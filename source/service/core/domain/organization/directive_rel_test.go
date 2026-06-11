package organization_test

import (
	"testing"

	"naokiagents/service/core/domain/organization"
)

func TestSanitizeDirectiveRel_DropsInvalidUUIDs(t *testing.T) {
	rel := organization.SanitizeDirectiveRel(organization.DirectiveRel{
		Agents:       []string{"not-a-uuid", "00000000-0000-4000-8000-000000000001"},
		Projects:     []string{"  ", "00000000-0000-4000-8000-000000000002"},
		Repositories: []string{"bad"},
		Globs:        []string{"", "*.go"},
		JobKinds:     []string{" ", "TICKETS_EVALUATION"},
	})
	if len(rel.Agents) != 1 || rel.Agents[0] != "00000000-0000-4000-8000-000000000001" {
		t.Fatalf("agents = %#v", rel.Agents)
	}
	if len(rel.Projects) != 1 {
		t.Fatalf("projects = %#v", rel.Projects)
	}
	if len(rel.Repositories) != 0 {
		t.Fatalf("repositories = %#v", rel.Repositories)
	}
	if len(rel.Globs) != 1 || rel.Globs[0] != "*.go" {
		t.Fatalf("globs = %#v", rel.Globs)
	}
	if len(rel.JobKinds) != 1 || rel.JobKinds[0] != "TICKETS_EVALUATION" {
		t.Fatalf("job kinds = %#v", rel.JobKinds)
	}
}

func TestMatchesDirectiveRel_EmptyRelMatchesAll(t *testing.T) {
	if !organization.MatchesDirectiveRel(organization.DirectiveRel{}, "agent-1", "proj-1", nil, "TICKETS_EVALUATION") {
		t.Fatal("empty rel should match")
	}
}

func TestMatchesDirectiveRel_AgentDimension(t *testing.T) {
	rel := organization.DirectiveRel{Agents: []string{"00000000-0000-4000-8000-00000000000a"}}
	if !organization.MatchesDirectiveRel(rel, "00000000-0000-4000-8000-00000000000a", "", nil, "") {
		t.Fatal("expected agent match")
	}
	if organization.MatchesDirectiveRel(rel, "00000000-0000-4000-8000-00000000000b", "", nil, "") {
		t.Fatal("expected no match for other agent")
	}
}

func TestMatchesDirectiveRel_JobKindSome(t *testing.T) {
	rel := organization.DirectiveRel{JobKinds: []string{"TICKETS_EXECUTION"}}
	if !organization.MatchesDirectiveRel(rel, "", "", nil, "TICKETS_EXECUTION") {
		t.Fatal("expected job kind match")
	}
	if organization.MatchesDirectiveRel(rel, "", "", nil, "TICKETS_EVALUATION") {
		t.Fatal("expected no match for other job kind")
	}
}

func TestMatchesDirectiveRel_RepoLink(t *testing.T) {
	linkID := "00000000-0000-4000-8000-0000000000aa"
	rel := organization.DirectiveRel{Repositories: []string{linkID}}
	if !organization.MatchesDirectiveRel(rel, "", "", []string{linkID}, "") {
		t.Fatal("expected repo link match")
	}
	if organization.MatchesDirectiveRel(rel, "", "", []string{"00000000-0000-4000-8000-0000000000bb"}, "") {
		t.Fatal("expected no match for other link")
	}
}
