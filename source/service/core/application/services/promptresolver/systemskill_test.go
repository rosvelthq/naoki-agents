package promptresolver_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/promptresolver"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
)

func bareResolver() promptresolver.Service {
	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			return &organization.Agent{ID: id, Name: "Naoki", Description: "bot", Status: organization.AgentStatusActive}, nil
		},
		ListSkillIDsFn: func(_ context.Context, _ string) ([]string, error) { return nil, nil },
	}
	skills := &testutil.MockOrgSkillRepository{}
	directives := &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(_ context.Context) ([]organization.Directive, error) { return nil, nil },
	}
	return promptresolver.NewService(agents, skills, directives)
}

func resolve(t *testing.T, toolNames []string) string {
	t.Helper()
	out, err := bareResolver().ResolveSystem(context.Background(), promptresolver.Input{
		AgentID:   "00000000-0000-4000-8000-00000000000a",
		JobKind:   string(job.KindExecution),
		ToolNames: toolNames,
	})
	if err != nil {
		t.Fatalf("ResolveSystem: %v", err)
	}
	return out
}

func TestResolveSystem_AttachesSystemSkillForMountedTools(t *testing.T) {
	out := resolve(t, []string{validateworkspace.Name, testworkspace.Name, donetool.Name})
	if !strings.Contains(out, "NAOKIFILE authoring") {
		t.Fatalf("built-in NAOKIFILE skill missing from execution prompt: %q", out)
	}
}

// The whole point of keying off tools: an agent without the NAOKIFILE tools must
// not be told to use them. This is what the deleted capability frame got wrong.
func TestResolveSystem_OmitsSystemSkillWhenToolsAreAbsent(t *testing.T) {
	out := resolve(t, []string{donetool.Name})
	if strings.Contains(out, "NAOKIFILE authoring") {
		t.Fatalf("skill attached without its tools mounted: %q", out)
	}
}

// Chat and evaluation turns resolve prompts without a tool list at all.
func TestResolveSystem_OmitsSystemSkillWithoutToolNames(t *testing.T) {
	out := resolve(t, nil)
	if strings.Contains(out, "NAOKIFILE authoring") {
		t.Fatalf("skill attached to a turn with no tools: %q", out)
	}
}
