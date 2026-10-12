package moved_test

import (
	"testing"

	"naokiagents/service/core/application/library/ticketeventappend/moved"
)

func TestDisplayMessage(t *testing.T) {
	got := moved.DisplayMessage(moved.Snapshot{Status: "BACKLOG", Substatus: "BACKLOG"}, moved.Snapshot{Status: "TO_DO", Substatus: "TO_DO"})
	if got != "Backlog → To Do" {
		t.Errorf("got %q", got)
	}
	got = moved.DisplayMessage(moved.Snapshot{Status: "IN_PROGRESS"}, moved.Snapshot{Status: "BLOCKED", Substatus: "DEPENDENCY"})
	if got != "In Progress → Blocked · Dependency" {
		t.Errorf("got %q", got)
	}
}
