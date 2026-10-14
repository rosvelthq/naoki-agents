package spawn

import (
	"context"
	"errors"
	"testing"

	"naokiagents/services/conversations"
)

type fakePort struct {
	command conversations.AppendSpawned
	message conversations.Message
	err     error
}

func (f *fakePort) AppendSpawned(_ context.Context, command conversations.AppendSpawned) (conversations.Message, error) {
	f.command = command
	return f.message, f.err
}

func TestExecuteDelegatesCommand(t *testing.T) {
	wantCommand := conversations.AppendSpawned{
		OrganizationID: "0190a000-0000-7000-8000-000000000001",
		ThreadID:       "0190a000-0000-7000-8000-000000000002",
		TicketID:       "0190a000-0000-7000-8000-000000000003",
		TicketKind:     "session",
		Name:           "Investigate flaky tests",
	}
	wantMessage := conversations.Message{ID: "0190a000-0000-7000-8000-000000000004"}
	port := &fakePort{message: wantMessage}

	got, err := New(port).Execute(context.Background(), wantCommand)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if port.command != wantCommand {
		t.Fatalf("AppendSpawned() command = %+v, want %+v", port.command, wantCommand)
	}
	if got.ID != wantMessage.ID {
		t.Fatalf("Execute() message id = %q, want %q", got.ID, wantMessage.ID)
	}
}

func TestExecuteReturnsPortError(t *testing.T) {
	wantErr := errors.New("append failed")
	_, err := New(&fakePort{err: wantErr}).Execute(context.Background(), conversations.AppendSpawned{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
}
