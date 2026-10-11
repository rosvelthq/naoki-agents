package generate_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	"naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// mockLLM is a minimal output.LLMClient for unit tests.
type mockLLM struct {
	CompleteFn func(ctx context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error)
}

type passthroughCompleter struct {
	attrs []llmusage.Attribution
}

func (m *passthroughCompleter) Complete(ctx context.Context, client output.LLMClient, attr llmusage.Attribution, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	m.attrs = append(m.attrs, attr)
	return client.Complete(ctx, msgs, opts)
}

func (m *mockLLM) Complete(ctx context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return m.CompleteFn(ctx, msgs, opts)
}
func (m *mockLLM) SendMessage(_ context.Context, _ []output.LLMMessage, _ []output.ToolSchema, _ output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (m *mockLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

const validBacklogJSON = `{
  "backlog": [
    {
      "id": "auth",
      "title": "Authentication",
      "icon": "lock-key",
      "children": [
        {"id": "auth-signup", "title": "User signup", "tech": "Supabase Auth · React", "priority": "Urgent", "estimate_tickets": 2}
      ]
    }
  ],
  "stories": [
    {
      "id": "auth-stories",
      "title": "Auth",
      "children": [
        {"id": "story-1", "title": "Sign up", "description": "As a visitor, I want to sign up so that I can use the app."}
      ]
    }
  ],
  "routes": [
    {
      "id": "auth-routes",
      "title": "Auth",
      "children": [
        {"id": "route-login", "title": "/login"}
      ]
    }
  ]
}`

func TestExecute_HappyPath(t *testing.T) {
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{Content: validBacklogJSON}, nil
		},
	}

	completer := &passthroughCompleter{}
	uc := generate.NewUseCase(llm, completer)
	resp, err := uc.Execute(context.Background(), generate.Command{
		Name:        "My App",
		Description: "A todo list app",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Backlog.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(resp.Backlog.Sections))
	}
	task := resp.Backlog.Sections[0].Children[0]
	if task.EstimateTickets != 2 {
		t.Fatalf("estimate_tickets = %d, want 2", task.EstimateTickets)
	}
	if len(resp.Backlog.Stories) != 1 {
		t.Fatalf("stories = %d, want 1", len(resp.Backlog.Stories))
	}
	if len(resp.Backlog.Routes) != 1 {
		t.Fatalf("routes = %d, want 1", len(resp.Backlog.Routes))
	}
	if len(completer.attrs) != 1 || completer.attrs[0].TurnKind != llmusage.TurnKindBacklogGeneration || completer.attrs[0].PlateKind != llmusage.PlateUnknown {
		t.Fatalf("usage attribution = %+v", completer.attrs)
	}
}

func TestExecute_StripMarkdownFences(t *testing.T) {
	fenced := "```json\n" + validBacklogJSON + "\n```"
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{Content: fenced}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err != nil {
		t.Fatalf("unexpected error stripping fences: %v", err)
	}
}

func TestExecute_ExtractsJSONObjectFromText(t *testing.T) {
	wrapped := "Here is the JSON:\n" + validBacklogJSON + "\nDone."
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{Content: wrapped}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err != nil {
		t.Fatalf("unexpected error extracting JSON object: %v", err)
	}
}

func TestExecute_RetriesTruncatedJSONWithCompactPrompt(t *testing.T) {
	calls := 0
	var secondSystemPrompt string
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			calls++
			if opts.MaxTokens != 6144 {
				t.Fatalf("MaxTokens = %d, want 6144", opts.MaxTokens)
			}
			if calls == 1 {
				return output.LLMCompleteResult{Content: `{"backlog":[`}, nil
			}
			for _, msg := range msgs {
				if msg.Role == output.LLMRoleSystem {
					secondSystemPrompt = msg.Content
				}
			}
			return output.LLMCompleteResult{Content: validBacklogJSON}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	resp, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if !strings.Contains(secondSystemPrompt, "Compact retry mode") {
		t.Fatalf("retry prompt missing compact retry guidance:\n%s", secondSystemPrompt)
	}
	if len(resp.Backlog.Sections) != 1 {
		t.Fatalf("sections = %d, want 1", len(resp.Backlog.Sections))
	}
}

func TestExecute_EstimateTicketsFloorOne(t *testing.T) {
	zeroEstimate := `{
		"backlog": [{"id":"s","title":"S","icon":"gear","children":[
			{"id":"t","title":"T","tech":"Go","priority":"Low","estimate_tickets":0}
		]}],
		"stories": [],
		"routes": []
	}`
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{Content: zeroEstimate}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	resp, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if est := resp.Backlog.Sections[0].Children[0].EstimateTickets; est != 1 {
		t.Fatalf("estimate_tickets = %d, want at least 1", est)
	}
}

func TestExecute_NameRequired(t *testing.T) {
	uc := generate.NewUseCase(&mockLLM{}, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: ""})
	if !errors.Is(err, backlogcommand.ErrNameRequired) {
		t.Fatalf("err = %v, want ErrNameRequired", err)
	}
}

func TestExecute_DescriptionTooLong(t *testing.T) {
	long := make([]byte, 2001)
	for i := range long {
		long[i] = 'a'
	}
	uc := generate.NewUseCase(&mockLLM{}, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{
		Name:        "App",
		Description: string(long),
	})
	if !errors.Is(err, backlogcommand.ErrDescriptionTooLong) {
		t.Fatalf("err = %v, want ErrDescriptionTooLong", err)
	}
}

func TestExecute_LLMError(t *testing.T) {
	errLLM := errors.New("provider unavailable")
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{}, errLLM
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err == nil {
		t.Fatal("expected error from LLM")
	}
}

func TestExecute_MalformedJSON(t *testing.T) {
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, _ []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			return output.LLMCompleteResult{Content: "not json at all"}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: "App"})
	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestExecute_EmptyDescriptionFallsBack(t *testing.T) {
	var capturedContent string
	llm := &mockLLM{
		CompleteFn: func(_ context.Context, msgs []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
			for _, m := range msgs {
				if m.Role == output.LLMRoleUser {
					capturedContent = m.Content
				}
			}
			return output.LLMCompleteResult{Content: validBacklogJSON}, nil
		},
	}

	uc := generate.NewUseCase(llm, &passthroughCompleter{})
	_, err := uc.Execute(context.Background(), generate.Command{Name: "My App", Description: ""})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedContent == "" {
		t.Fatal("no user message captured")
	}
	// Should include the fallback note, not empty description.
	if capturedContent == "App name: My App\n\nDescription: " {
		t.Fatal("empty description was passed through verbatim, expected fallback text")
	}
}
