package tickettracker_test

import (
	"testing"

	"naokiagents/service/core/domain/tickettracker"
)

func TestParseIntegration_Valid(t *testing.T) {
	tests := []struct {
		input string
		want  tickettracker.Integration
	}{
		{"INTERNAL", tickettracker.IntegrationInternal},
		{"JIRA", tickettracker.IntegrationJira},
		{"LINEAR", tickettracker.IntegrationLinear},
		{"GITHUB", tickettracker.IntegrationGitHub},
	}
	for _, tt := range tests {
		got, err := tickettracker.ParseIntegration(tt.input)
		if err != nil {
			t.Errorf("ParseIntegration(%q) error: %v", tt.input, err)
		}
		if got != tt.want {
			t.Errorf("ParseIntegration(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestParseIntegration_Invalid(t *testing.T) {
	invalid := []string{"internal", "jira", "NOTION", "", "unknown"}
	for _, s := range invalid {
		_, err := tickettracker.ParseIntegration(s)
		if err == nil {
			t.Errorf("ParseIntegration(%q) expected error, got nil", s)
		}
	}
}
