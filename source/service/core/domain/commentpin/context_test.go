package commentpin

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContextRejectsInvalidShapesAndCaps(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "unknown context key", body: `{"text":"x","extra":true}`},
		{name: "unknown ancestor key", body: `{"ancestors":[{"tag":"div","extra":true}]}`},
		{name: "component wrong type", body: `{"component":42}`},
		{name: "ancestor wrong type", body: `{"ancestors":"div"}`},
		{name: "missing ancestor tag", body: `{"ancestors":[{"id":"x"}]}`},
		{name: "too many ancestors", body: `{"ancestors":[{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"},{"tag":"div"}]}`},
		{name: "component cap", body: `{"component":"` + strings.Repeat("x", ContextMaxComponent+1) + `"}`},
		{name: "tag cap", body: `{"ancestors":[{"tag":"` + strings.Repeat("x", ContextMaxTag+1) + `"}]}`},
		{name: "id cap", body: `{"ancestors":[{"tag":"div","id":"` + strings.Repeat("x", ContextMaxID+1) + `"}]}`},
		{name: "class cap", body: `{"ancestors":[{"tag":"div","cls":"` + strings.Repeat("x", ContextMaxClass+1) + `"}]}`},
		{name: "ancestor component cap", body: `{"ancestors":[{"tag":"div","component":"` + strings.Repeat("x", ContextMaxComponent+1) + `"}]}`},
		{name: "text cap", body: `{"text":"` + strings.Repeat("x", ContextMaxText+1) + `"}`},
		{name: "JSON size cap", body: `{"text":"x",` + strings.Repeat(" ", ContextMaxJSONBytes) + `"component":"y"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got Context
			if err := json.Unmarshal([]byte(tc.body), &got); err == nil {
				t.Fatal("expected context validation error")
			}
		})
	}
}

func TestContextValueAndScanRoundTrip(t *testing.T) {
	want := &Context{
		Component: "Card",
		Ancestors: []ContextAncestor{{Tag: "button", ID: "save", Class: "primary", Component: "Button"}},
		Text:      "Save changes",
	}
	value, err := want.Value()
	if err != nil {
		t.Fatalf("Value error: %v", err)
	}

	var got Context
	if err := got.Scan(value); err != nil {
		t.Fatalf("Scan error: %v", err)
	}
	if !equalContext(want, &got) {
		t.Fatalf("round trip = %#v, want %#v", got, *want)
	}

	var old Context
	if err := old.Scan(nil); err != nil {
		t.Fatalf("Scan nil error: %v", err)
	}
}

func equalContext(a, b *Context) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}
