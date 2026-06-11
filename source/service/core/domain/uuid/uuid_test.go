package uuid_test

import (
	"testing"

	"naokiagents/service/core/domain/uuid"
)

func TestIsValid(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"00000000-0000-4000-8000-000000000001", true},
		{"00000000-0000-4000-8000-00000000000A", true},
		{" 00000000-0000-4000-8000-000000000001 ", true},
		{"not-a-uuid", false},
		{"", false},
		{"00000000-0000-4000-8000", false},
	}
	for _, tc := range tests {
		if got := uuid.IsValid(tc.in); got != tc.want {
			t.Errorf("IsValid(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFilterStrings(t *testing.T) {
	got := uuid.FilterStrings([]string{"not-a-uuid", "00000000-0000-4000-8000-000000000001", "  "})
	if len(got) != 1 || got[0] != "00000000-0000-4000-8000-000000000001" {
		t.Fatalf("FilterStrings = %#v", got)
	}
	if uuid.FilterStrings(nil) != nil {
		t.Fatal("expected nil for empty input")
	}
}
