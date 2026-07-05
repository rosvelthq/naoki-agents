package list_test

import (
	"context"
	"testing"

	listenvironments "naokiagents/service/core/application/usecases/orchestrator/resources/environments/list"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestExecute_EmptyList(t *testing.T) {
	uc := listenvironments.NewUseCase(listenvironments.Config{}, &testutil.MockEnvironmentRepository{})
	resp, err := uc.Execute(context.Background(), listenvironments.Command{TicketID: "t-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 0 || resp.Total != 0 {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestNewUseCase_PanicsWithoutRepository(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	listenvironments.NewUseCase(listenvironments.Config{}, nil)
}
