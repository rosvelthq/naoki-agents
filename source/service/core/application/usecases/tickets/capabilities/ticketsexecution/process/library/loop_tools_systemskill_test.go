package library

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/systemskill"
	agentlooptools "naokiagents/service/core/application/library/tools"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type stubNaokifileParser struct{ output.NaokifileParser }

// The prompt and the tool surface are assembled in different places, and a
// skill that keys off tool names is only correct if those names really are what
// the loop mounts. This walks the actual path: build the real execution tools,
// take their names, and ask the registry what an agent would be told.
func TestExecutionToolsActivateTheNaokifileSkill(t *testing.T) {
	t.Parallel()
	host := agentlooptools.NewHost(nil)
	deps := nfworkspace.Deps{
		Parser: stubNaokifileParser{},
		Scope: func(context.Context, string) (interfaces.NaokifileScope, bool) {
			return interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "proj", RepositoryID: "repo"}, true
		},
	}

	tools := ExecutionLoopTools(host, nil, nil, nil, MCPDeps{}, deps, nil)
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Schema().Name)
	}

	rendered := systemskill.Render(systemskill.NewCtx(string(job.KindExecution), "proj", names))
	if !strings.Contains(rendered, "NAOKIFILE authoring") {
		t.Fatalf("execution tools include the NAOKIFILE tools but the skill did not attach; tools=%v", names)
	}
}

// Without a parser the tools are not mounted, and the agent must not be handed
// instructions for tools it does not have.
func TestExecutionToolsWithoutNaokifileWiringOmitTheSkill(t *testing.T) {
	t.Parallel()
	tools := ExecutionLoopTools(agentlooptools.NewHost(nil), nil, nil, nil, MCPDeps{}, nfworkspace.Deps{}, nil)
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Schema().Name)
	}

	if rendered := systemskill.Render(systemskill.NewCtx(string(job.KindExecution), "proj", names)); rendered != "" {
		t.Fatalf("skill attached without the NAOKIFILE tools mounted: %q", rendered)
	}
}
