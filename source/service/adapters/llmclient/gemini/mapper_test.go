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

func TestToAPIContents_ReplaysThoughtSignatureOnFunctionCall(t *testing.T) {
	_, contents := toAPIContents([]output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "list projects"},
		{
			Role: output.LLMRoleAssistant,
			ToolCalls: []output.LLMToolCall{{
				ID:               "naoki_list_projects:1",
				Name:             "naoki_list_projects",
				Arguments:        []byte(`{}`),
				ThoughtSignature: "sig-abc",
			}},
		},
	})
	if len(contents) != 2 {
		t.Fatalf("contents len = %d", len(contents))
	}
	model := contents[1]
	if model.Role != "model" || len(model.Parts) != 1 || model.Parts[0].FunctionCall == nil {
		t.Fatalf("model turn = %+v", model)
	}
	if model.Parts[0].ThoughtSignature != "sig-abc" {
		t.Fatalf("thoughtSignature = %q, want sig-abc", model.Parts[0].ThoughtSignature)
	}
	if model.Parts[0].FunctionCall.Name != "naoki_list_projects" {
		t.Fatalf("name = %q", model.Parts[0].FunctionCall.Name)
	}
}

func TestFromSendResponse_CapturesThoughtSignature(t *testing.T) {
	resp := generateResponse{}
	resp.Candidates = append(resp.Candidates, struct {
		Content      content `json:"content"`
		FinishReason string  `json:"finishReason"`
	}{
		Content: content{
			Role: "model",
			Parts: []part{{
				FunctionCall:     &functionCall{Name: "naoki_list_projects", Args: []byte(`{}`)},
				ThoughtSignature: "sig-from-api",
			}},
		},
		FinishReason: "STOP",
	})
	out, err := fromSendResponse(resp, "gemini-3.8-flash")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.ToolCalls) != 1 || out.ToolCalls[0].ThoughtSignature != "sig-from-api" {
		t.Fatalf("tool calls = %+v", out.ToolCalls)
	}
}
