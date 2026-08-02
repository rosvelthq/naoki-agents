package environments

import (
	"strings"
	"testing"
)

func TestRenderBootstrapSiblingsHTML_waitsForIframeLoad(t *testing.T) {
	html := renderBootstrapSiblingsHTML(
		[]string{"https://sib.environments.localhost:8080/_naoki/session"},
		"tok",
		"/app",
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
	html := renderBootstrapSiblingsHTML(nil, "tok", "/app")
	if !strings.Contains(html, "if (left === 0) { finish(); return; }") {
		t.Fatal("expected immediate finish when no siblings")
	}
}
