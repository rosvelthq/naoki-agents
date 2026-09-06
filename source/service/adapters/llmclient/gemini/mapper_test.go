package gemini

import (
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestToAPIContents_SystemOnlySeedsUserContinue(t *testing.T) {
	sys, contents := toAPIContents([]output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "you are a bot"},
	})
	if sys == nil || len(sys.Parts) != 1 || sys.Parts[0].Text != "you are a bot" {
		t.Fatalf("system_instruction = %+v", sys)
	}
	if len(contents) != 1 || contents[0].Role != "user" {
		t.Fatalf("contents = %+v, want one user turn", contents)
	}
	if contents[0].Parts[0].Text != "Continue." {
		t.Fatalf("seed text = %q", contents[0].Parts[0].Text)
	}
}

func TestToAPIContents_PreservesUserTurn(t *testing.T) {
	_, contents := toAPIContents([]output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "sys"},
		{Role: output.LLMRoleUser, Content: "do the thing"},
	})
	if len(contents) != 1 || contents[0].Parts[0].Text != "do the thing" {
		t.Fatalf("contents = %+v", contents)
	}
}
