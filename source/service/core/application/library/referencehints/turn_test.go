package referencehints

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func TestForTurnBuildsNoHostWithoutASelection(t *testing.T) {
	built := false
	got := ForTurn(context.Background(), func() Host { built = true; return nil }, nil, "system",
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "just a question"}})
	if got != "system" || built {
		t.Fatalf("prompt=%q hostBuilt=%v", got, built)
	}
}

func TestForTurnAddsTheSectionForTheLatestSelection(t *testing.T) {
	web := &fakeExecutor{run: func(_ context.Context, argv []string) (unit.Result, error) {
		if argv[len(argv)-2] == "AGREGAR PRODUCTO MANUALMENTE" {
			return unit.Result{Stdout: "/workspace/src/components/items/AddItemForm.tsx:110:  Agregar producto manualmente\n"}, nil
		}
		return unit.Result{ExitCode: 1}, nil
	}}
	host := fakeHost{names: []string{"web"}, envs: map[string]unit.Executor{"web": web}}
	token := `⟦ctx {"label":"Button","content":"AGREGAR PRODUCTO MANUALMENTE","endpoint":"web:3000","route":"/"}⟧`
	got := ForTurn(context.Background(), func() Host { return host }, nil, "system", []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: token},
		{Role: output.LLMRoleAssistant, Content: "on it"},
	})
	if !strings.HasPrefix(got, "system\n\n## Selected element") || !strings.Contains(got, "src/components/items/AddItemForm.tsx:110") {
		t.Fatalf("prompt = %q", got)
	}
}

func TestForTurnLeavesThePromptWhenNoHostIsAvailable(t *testing.T) {
	got := ForTurn(context.Background(), func() Host { return nil }, nil, "system",
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: `⟦ctx {"content":"x"}⟧`}})
	if got != "system" {
		t.Fatalf("prompt = %q", got)
	}
}
