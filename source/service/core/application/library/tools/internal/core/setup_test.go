package core_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/library/tools/internal/core"
)

type setupHost struct {
	stubHost
	waited time.Duration
	still  bool
}

func (h setupHost) WaitForSetup(context.Context) (time.Duration, bool) { return h.waited, h.still }

func TestWaitForSetup(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		host core.Host
		want string
	}{
		{"host without phases", stubHost{}, ""},
		{"nothing to wait for", setupHost{}, ""},
		{"waited", setupHost{waited: 42 * time.Second}, "waited 42s for the environment to finish installing"},
		{"gave up", setupHost{waited: 5 * time.Minute, still: true}, "still installing dependencies (waited 300s)"},
	}
	for _, tc := range cases {
		got := core.WaitForSetup(context.Background(), tc.host)
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

// The note goes after the output so shell_run's "exit:" header stays first.
func TestWithSetupNote(t *testing.T) {
	t.Parallel()
	if got := core.WithSetupNote("exit: 0 · 1.0s\nok: true", "note: x"); got != "exit: 0 · 1.0s\nok: true\nnote: x" {
		t.Fatalf("got %q", got)
	}
	if got := core.WithSetupNote("body", ""); got != "body" {
		t.Fatalf("got %q", got)
	}
}
