package platformseeding

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
)

type fakeSeeder struct {
	locked   bool
	stored   map[string]string
	upserts  []string
	kept     []string
	archived int
	failOn   string
}

func (f *fakeSeeder) WithSeedLock(ctx context.Context, fn func(context.Context) error) (bool, error) {
	if f.locked {
		return false, nil
	}
	return true, fn(ctx)
}

func (f *fakeSeeder) UpsertBySourceKey(_ context.Context, n memory.PlatformNote) (bool, error) {
	if n.SourceKey == f.failOn {
		return false, errors.New("boom")
	}
	f.upserts = append(f.upserts, n.SourceKey)
	if f.stored[n.SourceKey] == n.ContentHash {
		return false, nil
	}
	f.stored[n.SourceKey] = n.ContentHash
	return true, nil
}

func (f *fakeSeeder) ArchiveMissing(_ context.Context, keep []string) (int, error) {
	f.kept = keep
	return f.archived, nil
}

func seeds() []memory.PlatformNote {
	return []memory.PlatformNote{
		{SourceKey: "platform/a.md", ContentHash: "ha"},
		{SourceKey: "platform/b.md", ContentHash: "hb"},
	}
}

func TestSyncIsIdempotent(t *testing.T) {
	f := &fakeSeeder{stored: map[string]string{}, archived: 1}
	svc := NewService(f, seeds())

	first, err := svc.Sync(context.Background())
	if err != nil || first.Upserted != 2 || first.Archived != 1 {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := svc.Sync(context.Background())
	if err != nil || second.Upserted != 0 {
		t.Fatalf("second = %+v, %v", second, err)
	}
	if !reflect.DeepEqual(f.kept, []string{"platform/a.md", "platform/b.md"}) {
		t.Fatalf("kept = %v", f.kept)
	}
}

func TestSyncSkipsWhenAnotherInstanceHoldsTheLock(t *testing.T) {
	f := &fakeSeeder{locked: true, stored: map[string]string{}}
	got, err := NewService(f, seeds()).Sync(context.Background())
	if err != nil || !got.Skipped || len(f.upserts) != 0 {
		t.Fatalf("got=%+v err=%v upserts=%v", got, err, f.upserts)
	}
}

func TestSyncRefusesAnEmptySeedSet(t *testing.T) {
	f := &fakeSeeder{stored: map[string]string{}}
	if _, err := NewService(f, nil).Sync(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
	if f.kept != nil {
		t.Fatal("archived with no seeds")
	}
}

func TestSyncReportsAnUpsertFailureAndDoesNotArchive(t *testing.T) {
	f := &fakeSeeder{stored: map[string]string{}, failOn: "platform/b.md"}
	if got, err := NewService(f, seeds()).Sync(context.Background()); err == nil || got != (interfaces.PlatformSeedResult{}) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if f.kept != nil {
		t.Fatal("archived after a failed upsert")
	}
}
