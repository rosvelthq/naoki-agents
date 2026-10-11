package list

import (
	"context"
	"testing"

	"naokiagents/service/core/ports/output"
)

type memThreads struct{}

func (memThreads) CreateThread(context.Context, output.NaokifileThread) (*output.NaokifileThread, error) {
	return nil, nil
}
func (memThreads) Create(context.Context, output.NaokifileThread) (*output.NaokifileThread, error) {
	return nil, nil
}
func (memThreads) GetByThread(context.Context, string, string) (*output.NaokifileThread, error) {
	return nil, nil
}
func (memThreads) ListByScope(_ context.Context, _, _, _ string) ([]output.NaokifileThread, error) {
	return []output.NaokifileThread{{ThreadID: "thr-1"}}, nil
}

func TestListThreads(t *testing.T) {
	uc := NewUseCase(memThreads{})
	resp, err := uc.Execute(context.Background(), Command{OrganizationID: "o", ProjectID: "p", RepositoryID: "r"})
	if err != nil || len(resp.Threads) != 1 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
}
