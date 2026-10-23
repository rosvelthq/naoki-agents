package sessionmemory

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/memory/memorytest"
	"naokiagents/service/core/domain/memory"
)

func TestSaveRejectsTextStillSensitiveAfterScrubbing(t *testing.T) {
	svc := NewService(memorytest.NewOrgNotes(), &memorytest.PlatformNotes{})
	svc.scrubFloor = func(string) bool { return true }
	_, err := svc.Save(context.Background(), interfaces.SessionMemorySaveRequest{
		Scope:    interfaces.SessionMemoryScope{OrganizationID: memorytest.ID(1), ProjectID: memorytest.ID(2)},
		ThreadID: memorytest.ID(3), TurnID: memorytest.ID(4), Kind: "LESSON", Title: "Useful lesson",
		Body: "The command is verified.", ScopeKind: "project",
	})
	if !errors.Is(err, memory.ErrSensitive) {
		t.Fatalf("err = %v", err)
	}
}
