package library

import "naokiagents/service/core/application/library/communication"

import "testing"

func TestSystemPromptForMode_AlwaysReturnsHelpPrompt(t *testing.T) {
	want := helpSystemPrompt + mcpSharingPrompt + "\n\n" + communication.PlainLanguage
	tests := []struct {
		name string
		mode Mode
	}{
		{name: "build", mode: ModeBuild},
		{name: "plan", mode: ModePlan},
		{name: "flexible", mode: ModeFlexible},
		{name: "unknown", mode: Mode("unknown")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SystemPromptForMode(tt.mode); got != want {
				t.Fatalf("SystemPromptForMode(%q) did not return the help prompt", tt.mode)
			}
			if got := SystemPromptForModeWithContext(tt.mode, ConversationContext{
				ProductType: "web",
				DesignStyle: "editorial",
			}); got != want {
				t.Fatalf("SystemPromptForModeWithContext(%q) did not return the help prompt", tt.mode)
			}
		})
	}
}
