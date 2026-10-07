package memorypromoter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

var _ output.MemoryPromotion = (*stubRepo)(nil)

type stubRepo struct {
	groups   []memory.PromotionCandidate
	blocked  map[string]bool
	inserted []memory.PlatformNote
	evidence []memory.PromotionEvidence
	title    string
}

func (s *stubRepo) PromotionCandidates(_ context.Context, title string, _ int) ([]memory.PromotionCandidate, error) {
	s.title = title
	return s.groups, nil
}

func (s *stubRepo) ProposalBlocked(_ context.Context, key string, _ []string) (bool, error) {
	return s.blocked[key], nil
}

func (s *stubRepo) InsertProposal(_ context.Context, n memory.PlatformNote, ev memory.PromotionEvidence) (bool, error) {
	s.inserted = append(s.inserted, n)
	s.evidence = append(s.evidence, ev)
	return true, nil
}

func (s *stubRepo) ListProposals(context.Context) ([]memory.PlatformProposal, error) { return nil, nil }

// stubLLM answers each call with the next reply; an error reply fails the call.
type stubLLM struct {
	replies []any
	calls   int
	prompts []string
}

func (s *stubLLM) Complete(_ context.Context, msgs []output.LLMMessage, _ output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	s.prompts = append(s.prompts, msgs[len(msgs)-1].Content)
	r := s.replies[s.calls%len(s.replies)]
	s.calls++
	if err, ok := r.(error); ok {
		return output.LLMCompleteResult{}, err
	}
	return output.LLMCompleteResult{Content: r.(string)}, nil
}

func (s *stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, errors.New("not used")
}

func (s *stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func reply(title, body string) string {
	b, _ := json.Marshal(map[string]string{"title": title, "body": body})
	return string(b)
}

func group(tags ...string) memory.PromotionCandidate {
	return memory.PromotionCandidate{
		Tags:        tags,
		Evidence:    memory.PromotionEvidence{Orgs: 2, Repositories: 3, Helpful: 9},
		Bodies:      []string{"RUN: npm run dev in acme-shop", "RUN: npm run dev"},
		SourceNames: []string{"acme/acme-shop", "Acme Inc", "acme", "globex/site-web", "Globex", "globex"},
	}
}

const goodReply = `{"title": "Node dev server: bind 0.0.0.0", "body": "RUN: npm run dev -- --host 0.0.0.0 --port $PORT"}`

func TestPromoteOnceProposesAGeneralizedRecipe(t *testing.T) {
	repo := &stubRepo{groups: []memory.PromotionCandidate{group("vite", "node")}}
	llm := &stubLLM{replies: []any{"```json\n" + goodReply + "\n```"}}
	got, err := NewPromoter(repo, llm, Config{}, nil).PromoteOnce(context.Background())
	if err != nil || got != (Counts{Proposed: 1}) {
		t.Fatalf("counts=%+v err=%v", got, err)
	}
	if repo.title != "How this repository runs" {
		t.Fatalf("candidates asked for %q", repo.title)
	}
	n := repo.inserted[0]
	if n.SourceKey != memory.ProposalSourceKey([]string{"node", "vite"}) || n.Kind != memory.PlatformRecipe ||
		n.Status != memory.PlatformProposed || n.Visibility != memory.VisibilityPrivate ||
		strings.Join(n.Audience, ",") != "naokifile" || strings.Join(n.Tags, ",") != "node,vite" ||
		n.Title != "Node dev server: bind 0.0.0.0" || n.ContentHash == "" {
		t.Fatalf("note = %+v", n)
	}
	if repo.evidence[0] != (memory.PromotionEvidence{Orgs: 2, Repositories: 3, Helpful: 9}) {
		t.Fatalf("evidence = %+v", repo.evidence[0])
	}
	// The lessons reach the model; the names used for the leak check do not.
	if !strings.Contains(llm.prompts[0], "Tags: node, vite") || strings.Contains(llm.prompts[0], "Acme Inc") {
		t.Fatalf("prompt = %q", llm.prompts[0])
	}
}

func TestPromoteOnceSkipsExistingKeysWithoutCallingTheModel(t *testing.T) {
	g := group("rails", "ruby")
	repo := &stubRepo{groups: []memory.PromotionCandidate{g}, blocked: map[string]bool{memory.ProposalSourceKey(g.Tags): true}}
	llm := &stubLLM{replies: []any{goodReply}}
	got, err := NewPromoter(repo, llm, Config{}, nil).PromoteOnce(context.Background())
	if err != nil || got != (Counts{}) || llm.calls != 0 || len(repo.inserted) != 0 {
		t.Fatalf("counts=%+v err=%v calls=%d inserted=%d", got, err, llm.calls, len(repo.inserted))
	}
}

func TestPromoteOnceRefusesLeaksSecretsAndBadReplies(t *testing.T) {
	cases := map[string]any{
		"org name":       reply("Acme setup", "RUN: npm run dev"),
		"repo name":      reply("Node dev server", "In ACME-SHOP run npm run dev"),
		"org slug":       reply("Node dev server", "globex uses yarn"),
		"url":            reply("Node dev server", "See https://docs.example.test/run"),
		"domain":         reply("Node dev server", "Preview at app.example.com"),
		"secret":         reply("Node dev server", "export GITHUB_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123"),
		"password pair":  reply("Node dev server", "DB_PASSWORD=hunter22 npm run dev"),
		"llm error":      fmt.Errorf("provider down: %w", output.ErrLLMTransient),
		"not json":       "Sure! Here is the recipe: bind to 0.0.0.0.",
		"too long title": reply(strings.Repeat("t", memory.TitleMax+1), "body"),
		"empty body":     reply("Node dev server", " "),
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			repo := &stubRepo{groups: []memory.PromotionCandidate{group("vite", "node")}}
			got, err := NewPromoter(repo, &stubLLM{replies: []any{r}}, Config{}, nil).PromoteOnce(context.Background())
			if err != nil || got != (Counts{Refused: 1}) || len(repo.inserted) != 0 {
				t.Fatalf("counts=%+v err=%v inserted=%+v", got, err, repo.inserted)
			}
		})
	}
}

func TestPromoteOnceCallsTheModelForAtMostFiveGroups(t *testing.T) {
	var groups []memory.PromotionCandidate
	for i := 0; i < 8; i++ {
		groups = append(groups, group(fmt.Sprintf("stack%d", i)))
	}
	// One already proposed: skipped without counting toward the cap.
	repo := &stubRepo{groups: groups, blocked: map[string]bool{memory.ProposalSourceKey([]string{"stack0"}): true}}
	// A failing call still counts: the cap bounds cost, not successes.
	llm := &stubLLM{replies: []any{errors.New("boom"), goodReply}}
	got, err := NewPromoter(repo, llm, Config{MaxGroups: 50}, nil).PromoteOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if llm.calls != MaxGroups || got.Proposed+got.Refused != MaxGroups || got.Refused != 3 {
		t.Fatalf("calls=%d counts=%+v", llm.calls, got)
	}
	for _, n := range repo.inserted {
		if n.SourceKey == memory.ProposalSourceKey([]string{"stack0"}) {
			t.Fatal("blocked group was proposed")
		}
	}
}
