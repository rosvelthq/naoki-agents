package run

import (
	"context"
	"strings"
	"testing"

	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library/tools/memorytools"
	"naokiagents/service/core/ports/output"
)

type echoTool struct{ agentlooptools.Tool }

func (echoTool) Execute(context.Context, output.LLMToolCall) (agentlooptools.ToolOutput, error) {
	return agentlooptools.ToolOutput{Content: "listing"}, nil
}

func TestSaveNudgeOnlyNearTheBudgetAndOnlyWhileNothingIsSaved(t *testing.T) {
	buf := &memorytools.RepoProfileBuffer{}
	tools := withSaveNudge(buf, 8, echoTool{})(echoTool{})
	read := tools[0]
	var nudged []bool
	for i := 0; i < 4; i++ {
		out, err := read.Execute(context.Background(), output.LLMToolCall{})
		if err != nil {
			t.Fatal(err)
		}
		nudged = append(nudged, strings.Contains(out.Content, "set_repo_profile"))
	}
	if nudged[0] || !nudged[1] || !nudged[3] {
		t.Fatalf("nudged = %v, want only from the 2nd call on (limit 8, nudge at 6 left)", nudged)
	}
	buf.Overview = "saved"
	if out, _ := read.Execute(context.Background(), output.LLMToolCall{}); strings.Contains(out.Content, "set_repo_profile") {
		t.Fatal("nudged after something was saved")
	}
	if _, ok := tools[1].(echoTool); !ok {
		t.Fatal("the saving tool must be passed through unwrapped")
	}
}
