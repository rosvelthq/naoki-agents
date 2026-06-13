package payload

import "testing"

func TestDecodePayload_OK(t *testing.T) {
	ref := "eval-1"
	p, err := DecodePayload([]byte(`{"tickets":["t-1"],"summary_ref":"eval-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tickets) != 1 || p.Tickets[0] != "t-1" {
		t.Fatalf("tickets: %+v", p.Tickets)
	}
	if p.SummaryRef == nil || *p.SummaryRef != ref {
		t.Fatalf("summary_ref: %+v", p.SummaryRef)
	}
}

func TestDecodePayload_Errors(t *testing.T) {
	cases := []string{
		"not-json",
		`{}`,
		`{"tickets":[]}`,
	}
	for _, raw := range cases {
		if _, err := DecodePayload([]byte(raw)); err == nil {
			t.Errorf("DecodePayload(%q): want error", raw)
		}
	}
}
