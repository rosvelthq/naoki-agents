package conversations

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func stateRow(t *testing.T, s *StateView) NewMessage {
	t.Helper()
	return NewMessage{Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventState, State: s}, nil)}
}

func TestStateEventValidation(t *testing.T) {
	full := &StateView{
		Title:       strings.Repeat("t", MaxStateTitleRunes),
		Summary:     strings.Repeat("ñ", MaxStateSummaryRunes),
		Done:        []string{"a", "b", "c", "d", strings.Repeat("é", MaxStateItemRunes)},
		Pending:     []string{"wire the login"},
		Decisions:   []string{"use Supabase auth"},
		TriedFailed: []string{"magic links: blocked by SMTP"},
	}
	valid := map[string]NewMessage{
		"summary only":     stateRow(t, &StateView{Summary: "Fixing the login page."}),
		"every field full": stateRow(t, full),
	}
	for name, m := range valid {
		if err := m.Validate(); err != nil {
			t.Errorf("%s: want valid, got %v", name, err)
		}
	}

	tooMany := []string{"1", "2", "3", "4", "5", "6"}
	invalidRows := map[string]NewMessage{
		"state without body":   stateRow(t, nil),
		"empty summary":        stateRow(t, &StateView{Title: "x", Summary: "  "}),
		"long title":           stateRow(t, &StateView{Title: strings.Repeat("t", MaxStateTitleRunes+1), Summary: "s"}),
		"long summary":         stateRow(t, &StateView{Summary: strings.Repeat("s", MaxStateSummaryRunes+1)}),
		"too many done":        stateRow(t, &StateView{Summary: "s", Done: tooMany}),
		"too many pending":     stateRow(t, &StateView{Summary: "s", Pending: tooMany}),
		"too many decisions":   stateRow(t, &StateView{Summary: "s", Decisions: tooMany}),
		"too many triedFailed": stateRow(t, &StateView{Summary: "s", TriedFailed: tooMany}),
		"long item":            stateRow(t, &StateView{Summary: "s", Pending: []string{strings.Repeat("p", MaxStateItemRunes+1)}}),
		"empty item":           stateRow(t, &StateView{Summary: "s", Decisions: []string{""}}),
		"state on a notice": {Type: TypeEvent, Payload: mustPayload(t,
			EventView{Kind: EventNotice, Text: "x", State: &StateView{Summary: "s"}}, nil)},
		"unknown field in state": {Type: TypeEvent, Payload: Payload{V: PayloadVersion,
			View: json.RawMessage(`{"kind":"state","state":{"summary":"s","secret":"x"}}`)}},
	}
	for name, m := range invalidRows {
		if err := m.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestStateEventRoundTripsItsView(t *testing.T) {
	in := StateView{Title: "Login", Summary: "Fixing the login.", Pending: []string{"deploy"}}
	m := stateRow(t, &in)
	var view EventView
	if err := m.Payload.DecodeView(&view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != EventState || view.State == nil || view.State.Summary != in.Summary || view.State.Pending[0] != "deploy" {
		t.Fatalf("view = %+v", view)
	}
}

func TestLatestEventsValidation(t *testing.T) {
	ok := LatestEvents{OrganizationID: "o", ThreadIDs: []string{"t1"}, Kind: EventState}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid query: %v", err)
	}
	tooMany := make([]string, MaxLatestEventsThreads+1)
	for i := range tooMany {
		tooMany[i] = "t"
	}
	for name, q := range map[string]LatestEvents{
		"no threads":   {OrganizationID: "o", Kind: EventState},
		"empty thread": {OrganizationID: "o", ThreadIDs: []string{""}, Kind: EventState},
		"no kind":      {OrganizationID: "o", ThreadIDs: []string{"t1"}},
		"too many":     {OrganizationID: "o", ThreadIDs: tooMany, Kind: EventState},
	} {
		if err := q.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}
