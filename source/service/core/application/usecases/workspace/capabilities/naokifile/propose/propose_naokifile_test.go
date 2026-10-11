package propose

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeParser struct {
	parseFn   func(context.Context, []byte) (naokifile.ParseResult, error)
	marshalFn func(naokifile.Naokifile) ([]byte, error)
}

func (f *fakeParser) Parse(ctx context.Context, text []byte) (naokifile.ParseResult, error) {
	if f.parseFn != nil {
		return f.parseFn(ctx, text)
	}
	return naokifile.ParseResult{Naokifile: validNaokifile(), NormalizedBytes: text}, nil
}

func (f *fakeParser) Marshal(n naokifile.Naokifile) ([]byte, error) {
	if f.marshalFn != nil {
		return f.marshalFn(n)
	}
	// Default: emit a marker-bearing canonical-shaped body so tests can
	// distinguish canonical bytes from raw LLM bytes.
	var b strings.Builder
	b.WriteString("COMPILER: \"" + n.Compiler + "\"\n")
	b.WriteString("TAG: \"" + n.Tag + "\"\n")
	b.WriteString("IMAGE:\n  NAME: \"" + n.Image.Name + "\"\n  BASE: \"" + n.Image.Base + "\"\n")
	return []byte(b.String()), nil
}

func validNaokifile() naokifile.Naokifile {
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "r-go",
		Image: naokifile.Image{
			Name: "r", Base: "golang:1.23", Workdir: "/app",
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add git"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "go mod download"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "go run ."}},
		}},
	}
}

type fakeLLM struct {
	got     []output.LLMMessage
	gotOpts output.LLMCompleteOptions
	resp    output.LLMCompleteResult
	err     error
	attr    llmusage.Attribution
}

type fakeCompleter struct{ llm *fakeLLM }

func (f fakeCompleter) Complete(ctx context.Context, client output.LLMClient, attr llmusage.Attribution, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	f.llm.attr = attr
	return client.Complete(ctx, msgs, opts)
}

func (f *fakeLLM) Complete(_ context.Context, msgs []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	f.got = msgs
	f.gotOpts = opts
	return f.resp, f.err
}

func (f *fakeLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	panic("unused")
}

func (f *fakeLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func newFixture(t *testing.T) (*UseCase, *fakeLLM, *testutil.MockVCSProvider, *testutil.MockVCSRepositoryRepository) {
	t.Helper()
	llm := &fakeLLM{
		resp: output.LLMCompleteResult{
			Content: "Here's a Go-flavored draft.\n\n```yaml\nIMAGE:\n  BASE: golang:1.23\n  TAG: r-go\n```\n\nUses go.mod.",
		},
	}
	provider := &testutil.MockVCSProvider{
		ListTreeFn: func(_ context.Context, _, _, _, _ string, _ bool) ([]vcs.TreeEntry, error) {
			return []vcs.TreeEntry{
				{Path: "go.mod", Type: "blob", Size: 100},
				{Path: "main.go", Type: "blob", Size: 50},
			}, nil
		},
		GetFileContentFn: func(_ context.Context, _, _, _, path string) ([]byte, error) {
			if path == "go.mod" {
				return []byte("module example.com/r\n\ngo 1.23\n"), nil
			}
			return nil, output.ErrFileNotFound
		},
	}
	repos := &testutil.MockVCSRepositoryRepository{
		GetByIDFn: func(_ context.Context, id string) (*vcs.Repository, error) {
			return &vcs.Repository{ID: id, InstallationID: "inst-1", InstallationRID: "12345", FullName: "octo/r", DefaultBranch: "main"}, nil
		},
	}
	registry := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(_ context.Context, _ string) (output.VCSProvider, error) { return provider, nil },
	}
	uc := NewUseCase(repos, registry, llm, fakeCompleter{llm: llm}, &fakeParser{}, "test-model", nil)
	return uc, llm, provider, repos
}

func newFixtureWithParser(t *testing.T, parser output.NaokifileParser) (*UseCase, *fakeLLM) {
	t.Helper()
	uc, llm, _, _ := newFixture(t)
	uc.parser = parser
	return uc, llm
}

func TestExecute_HappyPath(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	resp, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(string(resp.Draft), `BASE: "golang:1.23"`) {
		t.Errorf("draft missing canonical BASE: %q", resp.Draft)
	}
	if resp.Summary == "" {
		t.Error("summary empty")
	}
	if llm.gotOpts.Model != "test-model" {
		t.Errorf("model = %q, want test-model", llm.gotOpts.Model)
	}
	if len(llm.got) != 2 || llm.got[0].Role != output.LLMRoleSystem || llm.got[1].Role != output.LLMRoleUser {
		t.Errorf("messages = %+v", llm.got)
	}
	if !strings.Contains(llm.got[1].Content, "go.mod") {
		t.Errorf("user msg missing go.mod content")
	}
	if llm.attr.TurnKind != llmusage.TurnKindNaokifileProposal || llm.attr.PlateKind != llmusage.PlateUnknown {
		t.Errorf("usage attribution = %+v", llm.attr)
	}
}

func TestExecute_PreviousErrorIncludedInPrompt(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	_, err := uc.Execute(context.Background(), Command{
		RepositoryID:  "r-1",
		PreviousDraft: []byte("IMAGE:\n  BASE: bad\n"),
		Feedback: Feedback{
			Kind:    FeedbackBuildFailed,
			Message: "step `go build` failed: undefined symbol Foo",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	user := llm.got[1].Content
	if !strings.Contains(user, "IMAGE.BUILD") || !strings.Contains(user, "undefined symbol Foo") {
		t.Errorf("user msg missing build-failed block: %s", user)
	}
	if !strings.Contains(user, "BASE: bad") {
		t.Errorf("user msg missing prev draft block")
	}
}

func TestExecute_SmokeFailedFeedbackIncludesWorkflowAndLogTail(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	_, err := uc.Execute(context.Background(), Command{
		RepositoryID:  "r-1",
		PreviousDraft: []byte("IMAGE:\n  BASE: node:18\n"),
		Feedback: Feedback{
			Kind:     FeedbackSmokeFailed,
			Workflow: "SETUP",
			LogTail:  "npm ERR! peer dep missing: react@^19",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	user := llm.got[1].Content
	if !strings.Contains(user, "WORKFLOWS.SCRIPTS.SETUP") {
		t.Errorf("user msg missing workflow name: %s", user)
	}
	if !strings.Contains(user, "peer dep missing") {
		t.Errorf("user msg missing log tail: %s", user)
	}
}

func TestExecute_DuplicateFingerprintFeedback(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	_, err := uc.Execute(context.Background(), Command{
		RepositoryID:  "r-1",
		PreviousDraft: []byte("IMAGE:\n  BASE: node:18\n"),
		Feedback: Feedback{
			Kind:    FeedbackDuplicateFingerprint,
			Message: "BUILD_FAILED: missing make",
		},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	user := llm.got[1].Content
	if !strings.Contains(user, "already submitted") {
		t.Errorf("user msg missing duplicate framing: %s", user)
	}
	if !strings.Contains(user, "missing make") {
		t.Errorf("user msg missing prior feedback: %s", user)
	}
}

func TestExecute_NoFencedYAMLIsError(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	llm.resp = output.LLMCompleteResult{Content: "no yaml here, just prose"}
	_, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "no fenced YAML") {
		t.Errorf("err = %v", err)
	}
}

func TestExecute_RepoNotFound(t *testing.T) {
	uc, _, _, repos := newFixture(t)
	repos.GetByIDFn = func(_ context.Context, _ string) (*vcs.Repository, error) { return nil, nil }
	_, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestExecute_LLMErrorPropagates(t *testing.T) {
	uc, llm, _, _ := newFixture(t)
	llm.err = errors.New("boom")
	_, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}

func TestExecute_InjectsDefaultTagWhenMissing(t *testing.T) {
	// Parser that mirrors the TAG it sees in the input back into Naokifile
	// so we can observe whether ensureDefaultTag injected the default.
	parser := &fakeParser{
		parseFn: func(_ context.Context, text []byte) (naokifile.ParseResult, error) {
			n := validNaokifile()
			n.Tag = tagFromBytes(text)
			return naokifile.ParseResult{Naokifile: n, NormalizedBytes: text}, nil
		},
	}
	uc, llm := newFixtureWithParser(t, parser)
	llm.resp = output.LLMCompleteResult{
		Content: "summary\n\n```yaml\nCOMPILER: \"1.0\"\nIMAGE:\n  NAME: r\n  BASE: golang:1.23\n```\n",
	}
	resp, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(string(resp.Draft), `TAG: "autogen-v1"`) {
		t.Errorf("draft missing default TAG injection: %q", resp.Draft)
	}
}

func TestExecute_KeepsExistingTopLevelTag(t *testing.T) {
	parser := &fakeParser{
		parseFn: func(_ context.Context, text []byte) (naokifile.ParseResult, error) {
			n := validNaokifile()
			n.Tag = tagFromBytes(text)
			return naokifile.ParseResult{Naokifile: n, NormalizedBytes: text}, nil
		},
	}
	uc, llm := newFixtureWithParser(t, parser)
	llm.resp = output.LLMCompleteResult{
		Content: "summary\n\n```yaml\nCOMPILER: \"1.0\"\nTAG: \"v2\"\nIMAGE:\n  NAME: r\n  BASE: golang:1.23\n```\n",
	}
	resp, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(string(resp.Draft), "autogen-v1") {
		t.Errorf("default TAG should not have been injected: %q", resp.Draft)
	}
	if !strings.Contains(string(resp.Draft), `TAG: "v2"`) {
		t.Errorf("original TAG missing: %q", resp.Draft)
	}
}

func TestExecute_ParseFailureReturnsErrInvalidDraft(t *testing.T) {
	parser := &fakeParser{
		parseFn: func(context.Context, []byte) (naokifile.ParseResult, error) {
			return naokifile.ParseResult{}, errors.New("yaml: scanner error")
		},
	}
	uc, _ := newFixtureWithParser(t, parser)
	resp, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if !errors.Is(err, ErrInvalidDraft) {
		t.Fatalf("err = %v, want ErrInvalidDraft", err)
	}
	if len(resp.Draft) == 0 {
		t.Errorf("expected raw draft bytes for re-prompting, got empty")
	}
}

func TestExecute_ValidateFailureReturnsErrInvalidDraft(t *testing.T) {
	parser := &fakeParser{
		parseFn: func(_ context.Context, text []byte) (naokifile.ParseResult, error) {
			n := validNaokifile()
			n.Image.Build = nil // NormalizeDraft does not invent BUILD steps
			return naokifile.ParseResult{Naokifile: n, NormalizedBytes: text}, nil
		},
	}
	uc, _ := newFixtureWithParser(t, parser)
	_, err := uc.Execute(context.Background(), Command{RepositoryID: "r-1"})
	if !errors.Is(err, ErrInvalidDraft) {
		t.Fatalf("err = %v, want ErrInvalidDraft", err)
	}
	if !strings.Contains(err.Error(), "BUILD") {
		t.Errorf("validation detail missing from err: %v", err)
	}
}

func tagFromBytes(b []byte) string {
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "TAG:") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "TAG:"))
			rest = strings.Trim(rest, `"`)
			return rest
		}
	}
	return ""
}

func TestEnsureDefaultTag_IgnoresIndentedTag(t *testing.T) {
	// A nested `TAG:` (e.g. under IMAGE) should NOT count as the top-level
	// tag; the top-level injection still happens.
	in := []byte("COMPILER: \"1.0\"\nIMAGE:\n  TAG: nested\n  NAME: r\n")
	out := ensureDefaultTag(in)
	if !strings.HasPrefix(string(out), `TAG: "autogen-v1"`) {
		t.Errorf("expected default TAG prefix, got: %q", out)
	}
}

func TestExtractDraft_StripsFenceAndKeepsSummary(t *testing.T) {
	body, summary, err := extractDraft("Pre-fence note.\n\n```yaml\nIMAGE:\n  BASE: x\n```\n\nPost-fence note.")
	if err != nil {
		t.Fatalf("extractDraft: %v", err)
	}
	if string(body) != "IMAGE:\n  BASE: x" {
		t.Errorf("body = %q", body)
	}
	if !strings.Contains(summary, "Pre-fence") || !strings.Contains(summary, "Post-fence") {
		t.Errorf("summary = %q", summary)
	}
}
