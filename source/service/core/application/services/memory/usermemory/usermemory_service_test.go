package usermemory_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/application/services/memory/usermemory"
	"naokiagents/service/core/domain/memory"
)

const (
	alice = "00000000-0000-4000-8000-00000000000a"
	bob   = "00000000-0000-4000-8000-00000000000b"
)

func ptr(s string) *string { return &s }

func TestPutProfileValidatesEveryValueBeforeWritingAny(t *testing.T) {
	ctx := context.Background()
	repo := memorytest.NewUserNotes()
	svc := usermemory.NewService(repo)

	_, err := svc.PutProfile(ctx, alice, map[memory.ProfileKey]*string{
		memory.KeyLanguage: ptr("es"),
		memory.KeyDetails:  ptr("WITH_FILES"), // not a value of details
	}, memory.UserOriginUser)
	if !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	if got, _ := svc.Get(ctx, alice); !got.Profile.Empty() {
		t.Fatalf("a rejected PUT wrote %+v", got.Profile)
	}

	if _, err := svc.PutProfile(ctx, alice, map[memory.ProfileKey]*string{"mood": ptr("happy")}, memory.UserOriginUser); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("unknown key err = %v", err)
	}
}

func TestPutProfileSetsNormalizesAndClears(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())

	got, err := svc.PutProfile(ctx, alice, map[memory.ProfileKey]*string{
		memory.KeyTechnicalLevel: ptr("non_technical"),
		memory.KeyAddress:        ptr(" FORMAL "),
		memory.KeyLanguage:       ptr("ES"),
	}, memory.UserOriginAgent)
	if err != nil {
		t.Fatal(err)
	}
	p := got.Profile
	if p.TechnicalLevel != "NON_TECHNICAL" || p.Address != "FORMAL" || p.Language != "es" {
		t.Fatalf("profile = %+v", p)
	}

	got, err = svc.PutProfile(ctx, alice, map[memory.ProfileKey]*string{memory.KeyAddress: nil}, memory.UserOriginUser)
	if err != nil {
		t.Fatal(err)
	}
	if got.Profile.Address != "" || got.Profile.TechnicalLevel != "NON_TECHNICAL" {
		t.Fatalf("null cleared the wrong field: %+v", got.Profile)
	}
}

func TestAddNoteCapsAtTen(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())
	for i := 0; i < memory.FreeUserNotesMax; i++ {
		n, err := svc.AddNote(ctx, alice, fmt.Sprintf("note %d", i), memory.UserOriginUser)
		if err != nil {
			t.Fatal(err)
		}
		if n.ID == "" || n.CreatedAt.IsZero() || n.Origin != memory.UserOriginUser {
			t.Fatalf("returned note = %+v", n)
		}
	}
	if _, err := svc.AddNote(ctx, alice, "eleventh", memory.UserOriginUser); !errors.Is(err, memory.ErrLimitReached) {
		t.Fatalf("11th note err = %v", err)
	}
	// The cap is per account.
	if _, err := svc.AddNote(ctx, bob, "first", memory.UserOriginUser); err != nil {
		t.Fatalf("bob's first note: %v", err)
	}
}

func TestAddNoteRefusesSecretsAndBadLengths(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())
	for _, body := range []string{"my token=ghp_abcdefghijklmnopqrstuvwxyz0123", "password: hunter2hunter2"} {
		if _, err := svc.AddNote(ctx, alice, body, memory.UserOriginUser); !errors.Is(err, memory.ErrSensitive) {
			t.Fatalf("%q err = %v, want ErrSensitive", body, err)
		}
	}
	long := make([]byte, memory.UserNoteMax+1)
	for i := range long {
		long[i] = 'x'
	}
	if _, err := svc.AddNote(ctx, alice, string(long), memory.UserOriginUser); !errors.Is(err, memory.ErrInvalid) {
		t.Fatalf("201 chars err = %v", err)
	}
	if got, _ := svc.Get(ctx, alice); len(got.Notes) != 0 {
		t.Fatalf("refused notes were stored: %+v", got.Notes)
	}
}

func TestDeleteNoteOnlyOwnNotes(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())
	bobs, err := svc.AddNote(ctx, bob, "call me Bob", memory.UserOriginUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteNote(ctx, alice, bobs.ID); !errors.Is(err, memory.ErrNoteNotFound) {
		t.Fatalf("alice deleting bob's note err = %v", err)
	}
	if err := svc.DeleteNote(ctx, alice, "not-a-uuid"); !errors.Is(err, memory.ErrNoteNotFound) {
		t.Fatalf("malformed id err = %v", err)
	}
	if got, _ := svc.Get(ctx, bob); len(got.Notes) != 1 {
		t.Fatalf("bob's notes = %+v", got.Notes)
	}
	if err := svc.DeleteNote(ctx, bob, bobs.ID); err != nil {
		t.Fatal(err)
	}
}

func TestGetSeparatesProfileFromNotes(t *testing.T) {
	ctx := context.Background()
	svc := usermemory.NewService(memorytest.NewUserNotes())
	if _, err := svc.PutProfile(ctx, alice, map[memory.ProfileKey]*string{memory.KeyLength: ptr("SHORT")}, memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddNote(ctx, alice, "no emojis", memory.UserOriginAgent); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if got.Profile.Length != "SHORT" || len(got.Notes) != 1 || got.Notes[0].Body != "no emojis" || got.Notes[0].Origin != memory.UserOriginAgent {
		t.Fatalf("memory = %+v", got)
	}
}

func TestToolsAreBoundToTheAccount(t *testing.T) {
	svc := usermemory.NewService(memorytest.NewUserNotes())
	if tools := svc.Tools(""); len(tools) != 0 {
		t.Fatalf("tools without an account: %d", len(tools))
	}
	tools := svc.Tools(alice)
	if len(tools) != 1 || tools[0].Schema().Name != "naoki_remember_preference" {
		t.Fatalf("tools = %+v", tools)
	}
}
