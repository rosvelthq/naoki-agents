package environments

import (
	"reflect"
	"testing"
)

func TestParsePreviewToolsOrigins_acceptsAndNormalizes(t *testing.T) {
	got, err := ParsePreviewToolsOrigins(" https://App.Rosvelt.com , https://app.rosvelt.com:443,http://localhost:5173,http://ws.localhost,https://stg.rosvelt.com:8443/,http://127.0.0.1:3000,http://[::1]:5173,, ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"https://app.rosvelt.com",
		"http://localhost:5173",
		"http://ws.localhost",
		"https://stg.rosvelt.com:8443",
		"http://127.0.0.1:3000",
		"http://[::1]:5173",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParsePreviewToolsOrigins_empty(t *testing.T) {
	got, err := ParsePreviewToolsOrigins("  ")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposePreviewToolsOrigins_addsAppHostFromDomain(t *testing.T) {
	got, err := ComposePreviewToolsOrigins("", "stg.rosvelt.com")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://app.stg.rosvelt.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	got, err = ComposePreviewToolsOrigins("https://extra.example.com", "rosvelt.com")
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"https://extra.example.com", "https://app.rosvelt.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// Explicit list already has the app host — no duplicate.
	got, err = ComposePreviewToolsOrigins("https://app.stg.rosvelt.com", "stg.rosvelt.com")
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"https://app.stg.rosvelt.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParsePreviewToolsOrigins_rejects(t *testing.T) {
	for _, raw := range []string{
		"http://app.rosvelt.com",                     // plain http off loopback
		"app.rosvelt.com",                            // no scheme
		"https://app.rosvelt.com/x",                  // path
		"https://app.rosvelt.com?a=1",                // query
		"https://app.rosvelt.com#f",                  // fragment
		"https://u:p@app.rosvelt.com",                // userinfo
		"https://*.rosvelt.com",                      // wildcard
		"*",                                          // wildcard
		"javascript:alert(1)",                        // opaque
		"ftp://app.rosvelt.com",                      // scheme
		"https://ok.rosvelt.com,http://evil.example", // one bad entry fails all
	} {
		if got, err := ParsePreviewToolsOrigins(raw); err == nil {
			t.Errorf("ParsePreviewToolsOrigins(%q) = %v, want error", raw, got)
		}
	}
}
