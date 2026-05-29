package payload

import "testing"

func TestDecodePayload_OK(t *testing.T) {
	ref := "eval-1"
	p, err := DecodePayload([]byte(`{"ticket_id":"t-1","evaluation_ref":"eval-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.TicketID != "t-1" || p.EvaluationRef == nil || *p.EvaluationRef != ref {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_LegacyEvaluationShape(t *testing.T) {
	p, err := DecodePayload([]byte(`{"tickets":["t-1"],"summary_ref":"eval-2"}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.TicketID != "t-1" || p.EvaluationRef == nil || *p.EvaluationRef != "eval-2" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_Errors(t *testing.T) {
	cases := []string{
		"not-json",
		`{}`,
		`{"tickets":[]}`,
		`{"tickets":["a","b"]}`,
		`{"ticket_id":""}`,
	}
	for _, raw := range cases {
		if _, err := DecodePayload([]byte(raw)); err == nil {
			t.Errorf("DecodePayload(%q): want error", raw)
		}
	}
}
