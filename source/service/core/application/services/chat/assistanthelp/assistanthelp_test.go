package assistanthelp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

const (
	publicID  = "11111111-1111-1111-1111-111111111111"
	privateID = "22222222-2222-2222-2222-222222222222"
	otherID   = "33333333-3333-3333-3333-333333333333"
)

type fakeNotes struct {
	refs []memory.NoteRef
	byID map[string]*memory.PlatformNote
	err  error
}

func (f fakeNotes) ListIndex(context.Context, string, []string) ([]memory.NoteRef, error) {
	return f.refs, f.err
}
func (f fakeNotes) Search(context.Context, string, []string, int) ([]memory.NoteRef, error) {
	return f.refs, f.err
}
func (f fakeNotes) Get(_ context.Context, id string) (*memory.PlatformNote, error) {
	return f.byID[id], f.err
}

var _ output.PlatformNoteReader = fakeNotes{}

func TestTopicsAndSearchOnlyExposePublicAssistantFAQs(t *testing.T) {
	public := &memory.PlatformNote{ID: publicID, Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "Public FAQ", Body: "Public body"}
	private := &memory.PlatformNote{ID: privateID, Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPrivate, Audience: []string{"assistant"}, Title: "Private FAQ", Body: "Private body"}
	other := &memory.PlatformNote{ID: otherID, Kind: memory.PlatformRecipe, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "Recipe", Body: "Recipe body"}
	svc := NewService(fakeNotes{refs: []memory.NoteRef{{ID: publicID, Kind: "FAQ", Title: public.Title}, {ID: privateID, Kind: "FAQ", Title: private.Title}, {ID: otherID, Kind: "RECIPE", Title: other.Title}}, byID: map[string]*memory.PlatformNote{publicID: public, privateID: private, otherID: other}})
	for _, call := range []func(context.Context) ([]memory.NoteRef, error){svc.Topics, func(ctx context.Context) ([]memory.NoteRef, error) { return svc.Search(ctx, "faq") }} {
		refs, err := call(context.Background())
		if err != nil || len(refs) != 1 || refs[0].ID != publicID {
			t.Fatalf("refs=%+v err=%v", refs, err)
		}
	}
	if note, err := svc.Read(context.Background(), privateID); err != nil || note != nil {
		t.Fatalf("private read = %+v, %v", note, err)
	}
	if note, err := svc.Read(context.Background(), "bad-id"); err != nil || note != nil {
		t.Fatalf("bad id read = %+v, %v", note, err)
	}
}

func TestToolsValidateAndCapOutput(t *testing.T) {
	long := strings.Repeat("x", 9*1024)
	note := &memory.PlatformNote{ID: publicID, Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "Public FAQ", Body: long}
	svc := NewService(fakeNotes{refs: []memory.NoteRef{{ID: publicID, Kind: "FAQ", Title: note.Title}}, byID: map[string]*memory.PlatformNote{publicID: note}})
	tools := svc.Tools()
	bad, _ := tools[1].Execute(context.Background(), output.LLMToolCall{Arguments: []byte(`{"id":"bad"}`)})
	if bad.Content != "not found" {
		t.Fatalf("bad id = %q", bad.Content)
	}
	read, _ := tools[1].Execute(context.Background(), output.LLMToolCall{Arguments: []byte(`{"id":"` + publicID + `"}`)})
	if len(read.Content) > 8*1024 {
		t.Fatalf("read output is %d bytes", len(read.Content))
	}
	search, _ := tools[0].Execute(context.Background(), output.LLMToolCall{Arguments: []byte(`{"query":"faq"}`)})
	if !strings.Contains(search.Content, "["+publicID+"] Public FAQ") {
		t.Fatalf("search = %q", search.Content)
	}
}

func TestSearchCapsResultsAtSix(t *testing.T) {
	refs := make([]memory.NoteRef, 7)
	byID := make(map[string]*memory.PlatformNote, len(refs))
	for i := range refs {
		id := fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1)
		refs[i] = memory.NoteRef{ID: id, Kind: "FAQ", Title: fmt.Sprintf("FAQ %d", i)}
		byID[id] = &memory.PlatformNote{ID: id, Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: refs[i].Title, Body: "body"}
	}
	hits, err := NewService(fakeNotes{refs: refs, byID: byID}).Search(context.Background(), "faq")
	if err != nil || len(hits) != 6 {
		t.Fatalf("hits=%d err=%v", len(hits), err)
	}
}

func TestUnavailableHelpDoesNotLeakError(t *testing.T) {
	svc := NewService(fakeNotes{err: errors.New("down")})
	output, _ := svc.Tools()[0].Execute(context.Background(), output.LLMToolCall{Arguments: []byte(`{"query":"faq"}`)})
	if output.Content != "Rosvelt help is unavailable right now" {
		t.Fatalf("output = %q", output.Content)
	}
}

type countingNotes struct {
	fakeNotes
	lists *int
}

func (c countingNotes) ListIndex(ctx context.Context, a string, t []string) ([]memory.NoteRef, error) {
	*c.lists++
	return c.fakeNotes.ListIndex(ctx, a, t)
}

func TestTopicsAreCachedForTheTTL(t *testing.T) {
	id := "01a11796-9ee9-73c9-af52-4d4bb41af2a1"
	note := &memory.PlatformNote{ID: id, Kind: memory.PlatformFAQ, Visibility: memory.VisibilityPublic, Audience: []string{"assistant"}, Title: "How?"}
	lists := 0
	svc := NewService(countingNotes{fakeNotes{refs: []memory.NoteRef{{ID: id, Kind: "FAQ", Title: note.Title}}, byID: map[string]*memory.PlatformNote{id: note}}, &lists})
	now := time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	for range 3 {
		if got, err := svc.Topics(context.Background()); err != nil || len(got) != 1 {
			t.Fatalf("topics = %v, %v", got, err)
		}
	}
	now = now.Add(topicsTTL)
	if _, err := svc.Topics(context.Background()); err != nil {
		t.Fatal(err)
	}
	if lists != 2 {
		t.Fatalf("ListIndex calls = %d, want 2", lists)
	}
}
