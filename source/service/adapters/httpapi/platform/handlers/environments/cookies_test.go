package environments

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteEnvironmentHostAccessCookie_secureSetsFirstPartyAndCHIPS(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteEnvironmentHostAccessCookie(rec, "tok", true)
	cookies := rec.Header()["Set-Cookie"]
	if len(cookies) != 2 {
		t.Fatalf("expected 2 Set-Cookie headers, got %d: %v", len(cookies), cookies)
	}
	var hasLax, hasPartitioned bool
	for _, raw := range cookies {
		if !strings.Contains(raw, "Secure") {
			t.Fatalf("expected Secure, got %q", raw)
		}
		if strings.Contains(raw, "Domain=") {
			t.Fatalf("expected host-only cookie (no Domain attribute), got %q", raw)
		}
		if strings.Contains(raw, "SameSite=Lax") && !strings.Contains(raw, "Partitioned") {
			hasLax = true
		}
		if strings.Contains(raw, "SameSite=None") && strings.Contains(raw, "Partitioned") {
			hasPartitioned = true
		}
	}
	if !hasLax || !hasPartitioned {
		t.Fatalf("expected Lax + Partitioned cookies, got %v", cookies)
	}
}

func TestWriteEnvironmentHostAccessCookie_laxWhenNotPartitioned(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteEnvironmentHostAccessCookie(rec, "tok", false)
	raw := rec.Header().Get("Set-Cookie")
	if !strings.Contains(raw, "SameSite=Lax") {
		t.Fatalf("expected SameSite=Lax, got %q", raw)
	}
	if strings.Contains(raw, "Partitioned") {
		t.Fatalf("did not expect Partitioned, got %q", raw)
	}
	if strings.Contains(raw, "Domain=") {
		t.Fatalf("expected host-only cookie (no Domain attribute), got %q", raw)
	}
}
