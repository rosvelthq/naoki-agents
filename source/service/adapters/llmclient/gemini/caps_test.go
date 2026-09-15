package gemini

import "testing"

func TestDefaultCapabilities_ThinkingHighFor38(t *testing.T) {
	t.Parallel()
	caps := DefaultCapabilities.Resolve("gemini-3.8-flash")
	if caps.ThinkingLevel != "HIGH" {
		t.Fatalf("ThinkingLevel = %q, want HIGH", caps.ThinkingLevel)
	}
}

func TestDefaultCapabilities_UnknownModelOmitsThinking(t *testing.T) {
	t.Parallel()
	caps := DefaultCapabilities.Resolve("gemini-2.5-flash")
	if caps.ThinkingLevel != "" {
		t.Fatalf("ThinkingLevel = %q, want empty for unlisted models", caps.ThinkingLevel)
	}
}

func TestStaticCapabilities_NilSafe(t *testing.T) {
	t.Parallel()
	var s StaticCapabilities
	if got := s.Resolve("x"); got.ThinkingLevel != "" {
		t.Fatalf("nil map resolve = %+v", got)
	}
}
