package environments

import (
	"strings"
	"testing"
)

func TestRenderBootstrapSiblingsHTML_waitsForIframeLoad(t *testing.T) {
	html := renderBootstrapSiblingsHTML(
		[]string{"https://sib.naoki.localhost:8080/_naoki/session"},
		"tok",
		"/app",
		false,
	)
	if !strings.Contains(html, "addEventListener('load'") {
		t.Fatal("expected iframe load handshake")
	}
	if !strings.Contains(html, "armed = true") {
		t.Fatal("expected armed flag so about:blank does not finish early")
	}
	if strings.Contains(html, "setTimeout(function () { location.replace(then); }, 250)") {
		t.Fatal("must not navigate after a fixed 250ms without handshake")
	}
	if !strings.Contains(html, "setTimeout(finish, 5000)") {
		t.Fatal("expected safety-net timeout")
	}
}

func TestRenderBootstrapSiblingsHTML_noSiblingsNavigatesImmediately(t *testing.T) {
	html := renderBootstrapSiblingsHTML(nil, "tok", "/app", false)
	if !strings.Contains(html, "if (left === 0) { finish(); return; }") {
		t.Fatal("expected immediate finish when no siblings")
	}
}

func TestRenderOpenAndSiblingsHTML_carryToolsOptIn(t *testing.T) {
	const input = `name="tools" value="1"`
	if strings.Contains(renderOpenEnvironmentHTML("https://e/_naoki/session", "tok", "/", false), input) {
		t.Fatal("open HTML without opt-in must not post tools")
	}
	if !strings.Contains(renderOpenEnvironmentHTML("https://e/_naoki/session", "tok", "/", true), input) {
		t.Fatal("open HTML with opt-in must post tools=1 to the entry session")
	}
	sibs := []string{"https://a/_naoki/session", "https://b/_naoki/session"}
	if strings.Contains(renderBootstrapSiblingsHTML(sibs, "tok", "/", false), input) {
		t.Fatal("sibling forms without opt-in must not post tools")
	}
	if got := strings.Count(renderBootstrapSiblingsHTML(sibs, "tok", "/", true), input); got != len(sibs) {
		t.Fatalf("sibling forms carrying tools = %d, want %d", got, len(sibs))
	}
}
