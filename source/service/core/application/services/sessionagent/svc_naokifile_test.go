package sessionagent

import (
	"context"
	"strings"
	"testing"

	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	validateworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/validateworkspace"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type stubParser struct{}

func (stubParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{}, nil
}
func (stubParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

func sessionService(parser output.NaokifileParser) *service {
	return NewService(Deps{
		Tickets:         &testutil.MockTicketRepository{},
		Trackers:        &testutil.MockTicketTrackerRepository{},
		Links:           &testutil.MockVCSRepositoryLinkRepository{},
		Envs:            &testutil.MockEnvironmentRepository{},
		Provider:        &testutil.MockEnvironmentsProvider{},
		Loop:            stubLoop{},
		NaokifileParser: parser,
	}).(*service)
}

func sessionTools(t *testing.T, parser output.NaokifileParser) []agentloopsvc.Tool {
	t.Helper()
	got, err := sessionService(parser).tools(context.Background(), toolsRequest{
		AccountID: "acct-1",
		Ticket:    &ticket.Ticket{ID: "s1", Kind: ticket.KindInteractive},
		ProjectID: "p1",
		OrgID:     "o1",
	})
	if err != nil {
		t.Fatalf("tools: %v", err)
	}
	return got
}

func names(tools []agentloopsvc.Tool) map[string]bool {
	out := make(map[string]bool, len(tools))
	for _, tool := range tools {
		out[tool.Schema().Name] = true
	}
	return out
}

// The session agent is the one that edits repositories interactively, and it is
// where the Node migration was reported as done without ever opening the file
// that pins Node.
func TestSessionMountsNaokifileTools(t *testing.T) {
	got := names(sessionTools(t, stubParser{}))
	for _, want := range []string{validateworkspace.Name, testworkspace.Name} {
		if !got[want] {
			t.Fatalf("session is missing %q; it can edit the repo but not check it", want)
		}
	}
}

func TestSessionWithoutParserOmitsNaokifileTools(t *testing.T) {
	got := names(sessionTools(t, nil))
	if got[validateworkspace.Name] || got[testworkspace.Name] {
		t.Fatal("tools must not mount without a parser wired")
	}
}

// Sessions mount done; NAOKIFILE skill phrases completion with the gate when present.
// Judged git persist is a separate end-of-turn sub-agent (not principal git_persist).
func TestSessionSystemPromptCarriesNaokifileSkillWithDone(t *testing.T) {
	tools := sessionTools(t, stubParser{})
	got := names(tools)
	if !got["done"] {
		t.Fatalf("session must mount done; got %v", got)
	}
	if got["git_persist"] {
		t.Fatal("principal must not mount git_persist as happy path")
	}
	history := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "base session prompt"},
		{Role: output.LLMRoleUser, Content: "migrate node"},
	}

	conv := withSystemSkills(history, tools, "p1")
	system := conv[0].Content

	if !strings.HasPrefix(system, "base session prompt") {
		t.Fatalf("the original prompt must survive: %q", system)
	}
	if !strings.Contains(system, "NAOKIFILE authoring") {
		t.Fatalf("skill did not reach the session prompt: %q", system)
	}
	if !strings.Contains(system, "Session git persist") {
		t.Fatalf("session persist skill missing: %q", system)
	}
	if !strings.Contains(system, "`done`") {
		t.Fatal("with done mounted, the NAOKIFILE skill must name the completion gate")
	}
	for _, want := range []string{
		"toolchain lives here",
		"do not count",
		"once per active workspace",
	} {
		if !strings.Contains(system, want) {
			t.Fatalf("skill is missing the rule %q that this failure needed", want)
		}
	}
}

func TestWithSystemSkillsIsInertWithoutTools(t *testing.T) {
	history := []output.LLMMessage{{Role: output.LLMRoleSystem, Content: "base"}}
	if got := withSystemSkills(history, nil, "p1"); got[0].Content != "base" {
		t.Fatalf("nothing to attach must leave the prompt untouched: %q", got[0].Content)
	}
}
