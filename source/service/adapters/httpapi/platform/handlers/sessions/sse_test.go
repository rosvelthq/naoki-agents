package sessions

import (
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

func TestSSEEventData_DoneExposesCreditsNotUSD(t *testing.T) {
	name, data, err := sseEventData(sendlib.StreamEvent{
		Kind: sendlib.EventDone,
		Done: sendlib.DonePayload{
			StopReason:         "DONE",
			Tokens:             15,
			CreditsScaled:      200_000,
			CreditsScaleFactor: 1_000_000,
			TurnCount:          3,
			PlateTokens:        40,
			PlateCreditsScaled: 500_000,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if name != "done" {
		t.Fatalf("event = %q", name)
	}
	for _, forbidden := range []string{
		"cost_usd", "plate_cost_usd", "plate_cost_major",
		"cost_scaled", "currency", "scale_factor",
		"plate_cost_scaled", "plate_currency",
	} {
		if _, ok := data[forbidden]; ok {
			t.Fatalf("%s must not appear on billing SSE", forbidden)
		}
	}
	if data["credits_scaled"] != int64(200_000) {
		t.Fatalf("credits_scaled = %v", data["credits_scaled"])
	}
	if data["credits_scale_factor"] != int64(1_000_000) {
		t.Fatalf("credits_scale_factor = %v", data["credits_scale_factor"])
	}
	if data["plate_credits_scaled"] != int64(500_000) {
		t.Fatalf("plate_credits_scaled = %v", data["plate_credits_scaled"])
	}
}
