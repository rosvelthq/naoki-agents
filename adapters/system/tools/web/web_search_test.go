package web

import (
	"os"
	"testing"
)

func TestWebSearch_EmptyQuery(t *testing.T) {
	res := webSearch(map[string]interface{}{})
	if res.Success {
		t.Fatal("expected failure for empty query")
	}
}

func TestWebSearch_NoAPIKey(t *testing.T) {
	// Unset both env vars so we get "not configured" error
	oldBrave := os.Getenv("BRAVE_API_KEY")
	oldWeb := os.Getenv("WEB_SEARCH_API_KEY")
	os.Unsetenv("BRAVE_API_KEY")
	os.Unsetenv("WEB_SEARCH_API_KEY")
	defer func() {
		if oldBrave != "" {
			os.Setenv("BRAVE_API_KEY", oldBrave)
		}
		if oldWeb != "" {
			os.Setenv("WEB_SEARCH_API_KEY", oldWeb)
		}
	}()

	res := webSearch(map[string]interface{}{"query": "test"})
	if res.Success {
		t.Fatal("expected failure when no API key")
	}
	if res.Output == "" {
		t.Error("expected error message")
	}
}
