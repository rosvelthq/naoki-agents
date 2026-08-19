package sessions

import (
	"testing"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

func TestSSEEventData_DoneExposesScaledCostNotFloatUSD(t *testing.T) {
	name, data, err := sseEventData(sendlib.StreamEvent{
		Kind: sendlib.EventDone,
		Done: sendlib.DonePayload{
			StopReason:      "DONE",
			Tokens:          15,
			CostMicros:      20_000,
			Currency:        "USD",
			TurnCount:       2,
			PlateTokens:     40,
			PlateCostMicros: 50_000,
			PlateCurrency:   "USD",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if name != "done" {
		t.Fatalf("event = %q", name)
	}
	if _, ok := data["cost_usd"]; ok {
		t.Fatal("cost_usd must not appear on billing SSE")
	}
	if _, ok := data["plate_cost_usd"]; ok {
		t.Fatal("plate_cost_usd must not appear on billing SSE")
	}
	if _, ok := data["plate_cost_major"]; ok {
		t.Fatal("plate_cost_major must not appear on billing SSE")
	}
	if data["cost_scaled"] != int64(20_000) {
		t.Fatalf("cost_scaled = %v", data["cost_scaled"])
	}
	if data["scale_factor"] != int64(1_000_000) {
		t.Fatalf("scale_factor = %v", data["scale_factor"])
	}
	if data["currency"] != "USD" {
		t.Fatalf("currency = %v", data["currency"])
	}
	if data["plate_cost_scaled"] != int64(50_000) {
		t.Fatalf("plate_cost_scaled = %v", data["plate_cost_scaled"])
	}
	if data["plate_currency"] != "USD" {
		t.Fatalf("plate_currency = %v", data["plate_currency"])
	}
}
