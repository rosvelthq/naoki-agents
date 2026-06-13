package library_test

import (
	"strings"
	"testing"

	evaldisplay "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
)

func TestFormatDisplayMessage_SummaryOnly(t *testing.T) {
	summary := "Build the hero in src/app/page.tsx and src/app/globals.css."
	body := evaldisplay.FormatDisplayMessage(summary)
	if body != summary {
		t.Fatalf("display = %q, want summary only", body)
	}
	if strings.Contains(body, "Complexity") || strings.Contains(body, "Confidence") || strings.Contains(body, "Next step") {
		t.Fatalf("display must not include structured fields: %q", body)
	}
}

func TestFormatDisplayMessage_EmptySummary(t *testing.T) {
	if got := evaldisplay.FormatDisplayMessage("  "); got != "" {
		t.Fatalf("display = %q, want empty", got)
	}
}

func TestFormatTechnicalMessage_ForDownstreamAgents(t *testing.T) {
	summary := "Build the hero in src/app/page.tsx and src/app/globals.css."
	reasoning := "Single-page CSS task with layered effects."
	body := evaldisplay.FormatTechnicalMessage(summary, reasoning, []string{"octocat/hello"})
	if strings.Contains(body, "verdict=") || strings.Contains(body, "complexity=") || strings.Contains(body, "confidence=") {
		t.Fatalf("technical must not repeat JSON fields: %q", body)
	}
	if !strings.Contains(body, "repos=octocat/hello") {
		t.Fatalf("missing repos: %q", body)
	}
	if !strings.Contains(body, "plan:\n"+summary) {
		t.Fatalf("missing plan block: %q", body)
	}
	if !strings.Contains(body, "analysis:\n"+reasoning) {
		t.Fatalf("missing analysis block: %q", body)
	}
	if !strings.Contains(body, "files:\n- src/app/page.tsx") {
		t.Fatalf("missing extracted files: %q", body)
	}
	if strings.Contains(body, "**Complexity:**") || strings.Contains(body, "Next step:") {
		t.Fatal("technical must not use user markdown")
	}
}

func TestFormatDisplayAndTechnical_DoNotDuplicate(t *testing.T) {
	summary := "Implement auth module split across packages."
	reasoning := "High coupling between session and UI layers."
	display := evaldisplay.FormatDisplayMessage(summary)
	technical := evaldisplay.FormatTechnicalMessage(summary, reasoning, nil)
	if display != summary {
		t.Fatalf("display = %q", display)
	}
	if !strings.Contains(technical, summary) || !strings.Contains(technical, reasoning) {
		t.Fatal("technical must contain full plan and analysis")
	}
}

func TestLikelyFilePaths_DedupesAndSkipsFrameworkNames(t *testing.T) {
	paths := evaldisplay.LikelyFilePaths(
		"touch src/app/page.tsx and src/app/page.tsx again",
		"also src/app/globals.css",
		"built with Next.js 16",
	)
	if len(paths) != 2 || paths[0] != "src/app/globals.css" {
		t.Fatalf("paths = %v", paths)
	}
	for _, p := range paths {
		if strings.Contains(p, "Next") {
			t.Fatalf("unexpected framework token: %q", p)
		}
	}
}
