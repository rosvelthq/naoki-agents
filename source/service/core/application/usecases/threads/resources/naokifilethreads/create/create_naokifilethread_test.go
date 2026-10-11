package create

import (
	"context"
	"testing"

	"naokiagents/service/core/ports/output"
)

type memThreads struct {
	row output.NaokifileThread
}

func (m *memThreads) CreateThread(_ context.Context, row output.NaokifileThread) (*output.NaokifileThread, error) {
	row.ThreadID = "thr-1"
	m.row = row
	return &row, nil
}
func (m *memThreads) Create(context.Context, output.NaokifileThread) (*output.NaokifileThread, error) {
	return nil, nil
}
func (m *memThreads) GetByThread(context.Context, string, string) (*output.NaokifileThread, error) {
	return nil, nil
}
func (m *memThreads) ListByScope(context.Context, string, string, string) ([]output.NaokifileThread, error) {
	return nil, nil
}

func TestCreateThread(t *testing.T) {
	uc := NewUseCase(&memThreads{})
	resp, err := uc.Execute(context.Background(), Command{
		OrganizationID: "org", ProjectID: "prj", RepositoryID: "repo", Title: "Lab", CreatedBy: "acct",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Thread.ThreadID != "thr-1" {
		t.Fatalf("thread id = %q", resp.Thread.ThreadID)
	}
}
