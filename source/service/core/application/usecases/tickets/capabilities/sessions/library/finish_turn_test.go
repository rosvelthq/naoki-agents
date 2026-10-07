package library

import (
	"context"
	"testing"

	"naokiagents/service/core/application/library/threadturn"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/services/conversations"
)

// The commit the session agent reports for the turn lands on its turn_ended row.
func TestFinishTurnRecordsHead(t *testing.T) {
	const sha = "902c910bfeb553777a4a98bb19ac7368c323de65"
	var appended []conversations.NewMessage
	r := Runtime{Conversations: &testutil.MockConversationHistory{
		AppendFn: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			appended = append(appended, cmd.Messages...)
			return []conversations.Message{{ID: "ev"}}, nil
		},
	}}
	var events []StreamEvent
	r.finishTurn(context.Background(), PreparedRun{OrgID: "org", ChatThreadID: "thr"},
		threadturn.Marker{ID: "turn-1", Position: 1}, "DONE",
		threadturn.Head{SHA: sha, Branch: "naoki/exec/t1/1"}, false,
		func(ev StreamEvent) { events = append(events, ev) })

	if len(appended) != 1 {
		t.Fatalf("appended %d rows", len(appended))
	}
	var view conversations.EventView
	if err := appended[0].Payload.DecodeView(&view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != conversations.EventTurnEnded || view.Status != conversations.TurnCompleted ||
		view.HeadSHA != sha || view.Branch != "naoki/exec/t1/1" {
		t.Fatalf("view = %+v", view)
	}
	if len(events) == 0 || events[len(events)-1].Kind != EventTurnEnded {
		t.Fatalf("events = %+v", events)
	}
}
