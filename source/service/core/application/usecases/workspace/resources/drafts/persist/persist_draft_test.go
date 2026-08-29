package persist

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type memVirtuals struct {
	gotRepo string
	gotYAML []byte
	err     error
}

func (m *memVirtuals) GetByRepoID(context.Context, string) (output.VirtualNaokifile, error) {
	return output.VirtualNaokifile{}, output.ErrNaokifileNotFound
}
func (m *memVirtuals) Upsert(_ context.Context, repoID string, content []byte) (output.VirtualNaokifile, error) {
	m.gotRepo = repoID
	m.gotYAML = append([]byte(nil), content...)
	return output.VirtualNaokifile{}, m.err
}
func (m *memVirtuals) MarkSuperseded(context.Context, string) error { return nil }
func (m *memVirtuals) Delete(context.Context, string) error         { return nil }
func (m *memVirtuals) EnsureUnconfigured(context.Context, string) error {
	return nil
}
func (m *memVirtuals) SetWorkspaceStatus(context.Context, string, naokifile.WorkspaceStatus, string, bool) error {
	return nil
}
func (m *memVirtuals) GetWorkspace(context.Context, string) (output.NaokifileWorkspace, error) {
	return output.NaokifileWorkspace{}, output.ErrNaokifileWorkspaceNotFound
}
func (m *memVirtuals) ListWorkspacesByRepoIDs(context.Context, []string) (map[string]output.NaokifileWorkspace, error) {
	return map[string]output.NaokifileWorkspace{}, nil
}

func TestExecute_Upserts(t *testing.T) {
	mv := &memVirtuals{}
	uc := New(mv)
	want := []byte("COMPILER: \"1.0\"\n")
	_, err := uc.Execute(context.Background(), Command{RepoID: "r1", CanonicalYAML: want})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if mv.gotRepo != "r1" || string(mv.gotYAML) != string(want) {
		t.Fatalf("Upsert got repo=%q yaml=%q", mv.gotRepo, mv.gotYAML)
	}
}

func TestExecute_PropagatesUpsertError(t *testing.T) {
	mv := &memVirtuals{err: errors.New("db down")}
	uc := New(mv)
	_, err := uc.Execute(context.Background(), Command{RepoID: "r", CanonicalYAML: []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("want db error, got %v", err)
	}
}

func TestExecute_Validation(t *testing.T) {
	mv := &memVirtuals{}
	uc := New(mv)
	for name, cmd := range map[string]Command{
		"empty repo":      {RepoID: "", CanonicalYAML: []byte("a")},
		"empty yaml":      {RepoID: "r", CanonicalYAML: nil},
		"nil use case db": {RepoID: "r", CanonicalYAML: []byte("a")},
	} {
		t.Run(name, func(t *testing.T) {
			u := uc
			if name == "nil use case db" {
				u = New(nil)
			}
			_, err := u.Execute(context.Background(), cmd)
			if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
