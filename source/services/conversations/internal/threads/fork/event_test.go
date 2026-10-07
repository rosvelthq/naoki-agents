package fork

import (
	"strings"
	"testing"

	"naokiagents/services/conversations"
)

// The parent's trace of a fork names the child and the cut; a cut at 0 (none
// of the parent's rows) must survive the round trip, not vanish as "unset".
func TestForkedEventNamesChildAndCut(t *testing.T) {
	for _, at := range []int64{0, 41} {
		row, err := ForkedEvent("child-1", at)
		if err != nil {
			t.Fatalf("at %d: %v", at, err)
		}
		if row.Type != conversations.TypeEvent || row.TurnID != nil {
			t.Fatalf("at %d: row = %+v", at, row)
		}
		var v conversations.EventView
		if err := row.Payload.DecodeView(&v); err != nil {
			t.Fatal(err)
		}
		if v.Kind != conversations.EventForked || v.ToThreadID != "child-1" || v.AtPosition == nil || *v.AtPosition != at {
			t.Fatalf("at %d: view = %+v", at, v)
		}
		if !strings.Contains(string(row.Payload.View), `"atPosition":`) {
			t.Fatalf("at %d: view %s must carry atPosition", at, row.Payload.View)
		}
	}
	if _, err := ForkedEvent("", 3); err == nil {
		t.Fatal("a forked event without its child must not validate")
	}
}
