package tickets

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDueDate(t *testing.T) {
	due, clear, err := parseDueDate(nil)
	if err != nil || due != nil || clear {
		t.Errorf("absent = (%v, %v, %v), want unchanged", due, clear, err)
	}
	due, clear, err = parseDueDate(json.RawMessage(`null`))
	if err != nil || due != nil || !clear {
		t.Errorf("null = (%v, %v, %v), want clear", due, clear, err)
	}
	due, clear, err = parseDueDate(json.RawMessage(`"2026-10-13T00:00:00Z"`))
	if err != nil || clear || due == nil || !due.Equal(time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("timestamp = (%v, %v, %v), want 2026-10-13", due, clear, err)
	}
	for _, bad := range []string{`"tomorrow"`, `"2026-10-13"`, `13`} {
		if _, _, err := parseDueDate(json.RawMessage(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}
